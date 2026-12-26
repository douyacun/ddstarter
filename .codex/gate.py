#!/usr/bin/env python3
"""DDStarter 本地门禁。Git 仅保存本机回执，项目不分发审批结果。"""
import hashlib
import itertools
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parent.parent
os.chdir(ROOT)
MODULES = {"api_go": "api", "agent_go": "agent", "admin_react": "admin", "mobile_uniapp": "mobile"}
HOOK = b'#!/bin/sh\nset -eu\nexec python3 .codex/gate.py staged\n'


def run(*args, cwd=ROOT):
    subprocess.run(args, cwd=cwd, check=True)


def git(*args, cwd=ROOT):
    env = os.environ.copy()
    if cwd != ROOT:
        # 提交钩子可能导出了当前仓的临时索引，不能用它核验其他仓。
        for key in ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
                    "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX"):
            env.pop(key, None)
    return subprocess.check_output(["git", *args], cwd=cwd, env=env).decode().rstrip("\n")


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def selected(workspace):
    manifest = workspace / "ddstarter.yaml"
    if manifest.exists():
        targets = json.loads(manifest.read_text())["targets"]
        dirs = [d for d, name in MODULES.items() if name in targets]
        for d in MODULES:
            present = (workspace / d).is_dir()
            require(present == (d in dirs), "模块目录与项目声明不符 " + d)
        return dirs
    return [d for d in MODULES if (workspace / d).is_dir() or (workspace / "cli/go.mod").exists()]


def modules():
    if not Path("ddstarter.yaml").exists() and not Path("cli/go.mod").exists() and (ROOT.name == "proto" or Path("buf.yaml").exists()):
        require(Path("buf.yaml").is_file(), "协议仓缺少 buf.yaml")
        return []
    if not Path("ddstarter.yaml").exists() and not Path("cli/go.mod").exists() and (ROOT.name in MODULES or Path("checks/pre-commit").exists()):
        dirs = [Path(".")]
    else:
        dirs = [Path(d) for d in selected(ROOT)]
    require(dirs, "未发现受管模块")
    for d in dirs:
        for file in ("checks/pre-commit", "GNUmakefile", "AGENTS.md"):
            require((d / file).is_file(), f"缺少本地门禁 {d / file}")
    return dirs


def install():
    require(subprocess.run(["git", "config", "--get", "core.hooksPath"], stdout=subprocess.DEVNULL).returncode == 1,
            "保留已有 core.hooksPath，请手工串联 python3 .codex/gate.py staged")
    dest = Path(git("rev-parse", "--git-path", "hooks/pre-commit"))
    dest.parent.mkdir(exist_ok=True, parents=True)
    require(not dest.is_symlink(), "保留已有链接")
    # 只迁移完全匹配的旧版模板链，不能覆盖自定义脚本。
    old = [(d / "checks/pre-commit").read_bytes() for d in reversed(modules())]
    known = {b"".join(parts) for n in range(1, len(old)+1) for parts in itertools.combinations(old, n)}
    if dest.exists():
        require(dest.read_bytes() in known | {HOOK}, "保留已有钩子，请手工串联 python3 .codex/gate.py staged")
    with tempfile.NamedTemporaryFile(dir=dest.parent, delete=False) as tmp:
        tmp.write(HOOK)
    os.chmod(tmp.name, 0o755)
    os.replace(tmp.name, dest)


def changed():
    return set(filter(None, (git("diff", "--name-only", "-z", "HEAD") + "\0" +
                             git("ls-files", "-oz", "--exclude-standard")).split("\0")))


def affected(paths):
    dirs = modules()
    if Path(".") in dirs or any(p.split("/")[0] not in MODULES for p in paths):
        return dirs
    return [d for d in dirs if not paths or any(p.startswith(str(d)+"/") for p in paths)]


def quick(dirs):
    for d in dirs:
        run("make", "arch-check", cwd=d)
        if (d / "tests/check-i18n.cjs").exists():
            run("pnpm", "i18n:check", cwd=d)


def staged_checks():
    for d in modules():
        run("sh", str(d / "checks/pre-commit"))
    # 控制文件必须与待提交版本一致，禁止只从工作区临时补齐缺失的门禁。
    for d in modules():
        for rel in ("GNUmakefile", "checks/pre-commit", "AGENTS.md"):
            require(git("ls-files", "--", str(d / rel)), "暂存快照缺少 " + str(d / rel))
    files = git("diff", "--cached", "--name-only", "-z").split("\0")
    require(not any(p.startswith("proto/gen/") or Path("buf.yaml").exists() and p.startswith("gen/") for p in files),
            "禁止提交协议生成物")


def snapshot():
    require(not git("diff", "--name-only") and not git("ls-files", "-o", "--exclude-standard"),
            "有未暂存或未跟踪文件，请使用隔离工作树，不要代为暂存无关改动")
    state = {"base": git("rev-parse", "HEAD"), "tree": git("write-tree")}
    # 分仓验证还依赖同级协议或消费端。绑定实际树，联合提交后内容相同时无需重验。
    if Path("buf.yaml").exists() or Path(".") in modules():
        workspace = ROOT.parent
        manifest = workspace / "ddstarter.yaml"
        require(manifest.exists(), "分仓完整验证需要在上级恢复 ddstarter.yaml 和联合工作区")
        needs_proto = Path("go.mod").exists() or Path("package.json").exists() and "@ddstarter/proto" in Path("package.json").read_text()
        peers = selected(workspace) if Path("buf.yaml").exists() else ["proto"] if needs_proto else []
        state["workspace"] = {f: hashlib.sha256((workspace/f).read_bytes()).hexdigest()
                              for f in ("ddstarter.yaml", "go.work", "pnpm-workspace.yaml") if (workspace/f).exists()}
        for name in peers:
            peer = workspace / name
            require((peer / ".git").exists(), "缺少联合检出 " + name)
            require(name != "proto" or (peer / "buf.yaml").is_file(), "缺少共享协议 proto/buf.yaml")
            require(not git("diff", "--name-only", cwd=peer) and not git("ls-files", "-o", "--exclude-standard", cwd=peer),
                    "联合检出有未暂存变更 " + name)
            state["workspace"][name] = git("write-tree", cwd=peer)
    return state


def requires_db(module, paths):
    for path in paths:
        if path.endswith(".proto") or path.endswith(".sql") and (path.startswith(module + "/") or Path(".") in modules()):
            return True
        if not path.endswith(".go") or path.endswith("_test.go"):
            continue
        if path.startswith(module + "/") or Path(".") in modules():
            return True
    return False


def verify():
    state = snapshot()
    require(changed(), "暂无暂存变更")
    evidence.unlink(missing_ok=True)
    # 保存上一轮独审发现，返修时仍可复核；旧记录不能继续放行。
    if review.exists():
        review.replace(data / "previous-review.json")
    staged_checks()
    paths = changed()
    dirs = affected(paths)
    split = Path(".") in dirs or (ROOT / "buf.yaml").exists()
    workspace = ROOT.parent if split else ROOT
    if split and (ROOT / "buf.yaml").exists():
        dirs = [workspace / d for d in selected(workspace)]
        require(dirs, "协议独立仓需要联合检出消费端")
    require(dirs, "拒绝空验证")
    needs_proto = any((d / "go.mod").exists() or (d / "package.json").exists() and
                      "@ddstarter/proto" in (d / "package.json").read_text() for d in dirs)
    require(not needs_proto or (workspace / "proto/buf.yaml").is_file(), "缺少共享协议 proto/buf.yaml")
    if (workspace / "proto/buf.yaml").exists():
        cli = workspace / "cli/bin/ddstarter"
        if (workspace / "cli/go.mod").exists():
            run("go", "build", "-o", "bin/ddstarter", ".", cwd=workspace / "cli")
        run(str(cli) if cli.exists() else "ddstarter", "gen", "proto", cwd=workspace)
    if Path("cli/go.mod").exists() and any(p.startswith(("cli/", "scripts/", ".codex/", ".agents/")) for p in paths):
        run("go", "test", "./...", cwd="cli")
        run("go", "vet", "./...", cwd="cli")
        run("cli/bin/ddstarter", "doctor")
        run("sh", "scripts/verify-combinations.sh")
    skipped = []
    for d in dirs:
        name = d.resolve().name if d != Path(".") else ROOT.name
        for module, key in [("api_go", "PRIME_ROLE_TEST_DSN"), ("agent_go", "AGENT_TEST_DSN")]:
            if name == module and not os.getenv(key):
                skipped.append(key)
                print("未验证 MySQL", key, flush=True)
                require(not requires_db(module, paths), "服务端或契约改动需配置独立测试库 " + key)

        run("make", "verify", cwd=d)
    require(snapshot() == state, "验证期间内容变化，请重验")
    record = dict(state, skipped=skipped, modules=[str(d) for d in dirs])
    evidence.write_text(json.dumps(record))
    print("请独立审查者核对 git diff --cached 和验证输出，填写", review)
    print(json.dumps(dict(record, reviewer="", findings=[], decision="pending", checks="", risks=""), ensure_ascii=False))


def check_review():
    require(evidence.exists(), "缺少本地完整验证，请运行 python3 .codex/gate.py verify")
    record = json.loads(evidence.read_text())
    require(all(record.get(k) == v for k, v in snapshot().items()), "差异已变化，重新验证与独审")
    require(review.exists(), "未独审，禁止提交")
    result = json.loads(review.read_text())
    require(all(result.get(k) == v for k, v in record.items()), "审查与验证快照不一致")
    require(result.get("decision") == "pass" and result.get("findings") == [], "未通过或仍有未解决问题")
    for key in ("reviewer", "checks", "risks"):
        require(isinstance(result.get(key), str) and result[key].strip(), "独审记录缺少 " + key)
    author = git("var", "GIT_AUTHOR_IDENT").split(" <", 1)[0]
    require(result["reviewer"].strip().casefold() not in {author.casefold(), git("config", "user.name").casefold(), "self", "自查"}, "作者自查不能放行")
    print("本地验证及独审记录已核对", record["tree"])


def post():
    # 按实际工作树内容去重，避免每次只读 Shell 操作重复构建。
    paths = changed()
    digest = hashlib.sha256()
    for p in sorted(paths):
        file = Path(p)
        digest.update(os.fsencode(p) + b"\0")
        if file.is_symlink():
            digest.update(os.fsencode(os.readlink(file)))
        elif file.is_file():
            digest.update(hashlib.sha256(file.read_bytes()).digest())
    cache = data / "last-check"
    if not paths:
        cache.unlink(missing_ok=True)
        return
    if cache.exists() and cache.read_text() == digest.hexdigest():
        return
    with tempfile.TemporaryFile() as log:
        with subprocess.Popen([sys.executable, __file__, "quick"], stdout=log, stderr=log) as proc:
            status = proc.wait()
        if status:
            log.seek(0)
            print(log.read().decode(errors="replace")[-1800:], file=sys.stderr)
            sys.exit(2)
    cache.write_text(digest.hexdigest())


def main(action):
    global data, evidence, review
    if not (ROOT / ".git").exists() and (ROOT / "ddstarter.yaml").exists():
        mode = json.loads(Path("ddstarter.yaml").read_text())["git"]
        if mode != "separate":
            require(action in ("quick", "post"), "未初始化 Git，无法核对暂存区与独审")
            quick(modules())
            return
        count = 0
        if Path("proto").exists():
            require(Path("proto/buf.yaml").is_file(), "缺少共享协议 proto/buf.yaml")
        for name in selected(ROOT) + (["proto"] if Path("proto/buf.yaml").exists() else []):
            child = ROOT / name
            require((child / ".git").exists() and (child / ".codex/gate.py").exists(), "分仓缺少本地门禁 " + name)
            if action not in ("install", "quick") and not git("status", "--porcelain", cwd=child):
                continue
            run(sys.executable, ".codex/gate.py", action, cwd=child)
            count += 1
        require(count or action == "post", "暂无分仓变更")
        return
    if action == "quick":
        quick(affected(changed()))
        return

    require(Path(git("rev-parse", "--show-toplevel")).resolve() == ROOT, "请从目标仓执行")
    data = Path(git("rev-parse", "--git-path", "ddstarter-review"))
    data.mkdir(exist_ok=True)
    evidence, review = data / "verified.json", data / "review.json"
    if action == "install":
        install()
    elif action == "post":
        post()
    elif action == "verify":
        verify()
    elif action == "staged":
        staged_checks()
        check_review()
    elif action == "status":
        check_review()
    else:
        sys.exit("install | quick | post | verify | status | staged")


if __name__ == "__main__":
    try:
        main(sys.argv[1])
    except subprocess.CalledProcessError as exc:
        sys.exit(exc.returncode)

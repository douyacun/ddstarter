package main

import "strings"

// completion 为两种 Shell 共享候选项，按前一参数收窄值域，保留逗号前已选的目标。
func completion(args []string, r *result) error {
	if len(args) != 1 || (args[0] != "zsh" && args[0] != "bash") {
		return invalid(commandHelp["completion"])
	}
	head := `_ddstarter() {
 local cur="${COMP_WORDS[COMP_CWORD]}" prev="${COMP_WORDS[COMP_CWORD-1]}" cmd="${COMP_WORDS[1]}" sub="${COMP_WORDS[2]}" n=$COMP_CWORD
`
	tail := ` COMPREPLY=( $(compgen -W "$choices" -- "$cur") )
}
complete -o default -F _ddstarter ddstarter`
	if args[0] == "zsh" {
		head = `_ddstarter() {
 local cur="${words[CURRENT]}" prev="${words[CURRENT-1]}" cmd="${words[2]}" sub="${words[3]}" n=$((CURRENT-1))
`
		tail = ` if [[ -z "$choices" ]]; then _files; else compadd -- ${=choices}; fi
}
compdef _ddstarter ddstarter`
	}
	r.Message = head + ` local choices="" prefix="" item="" list=""
 if (( n == 1 )) || [[ "$cmd" == help ]]; then
   choices="create add config setup reset-password doctor info version check verify start dev build gen infra docker deploy rollback status pack self completion help"
 else
   case "$prev" in
     --targets) list="` + strings.Join(targets, " ") + `"; case "$cmd" in setup|start|dev|build|verify) list="api admin web mobile desktop";; esac ;;
     --platforms) list="` + strings.Join(platforms, " ") + `" ;;
     --preset) choices="` + strings.Join(presetNames, " ") + `" ;;
     --git|git) choices="mono separate none" ;;
     --langfuse) choices="env manual off" ;;
     --services) choices="shared docker manual later" ;;
     --mode) choices="shared docker manual deps" ;;
     --deploy) choices="docker none" ;;
     deploy) if [[ "$cmd" == config ]]; then choices="docker none"; else choices="--env --version --dry-run --json --yes"; fi ;;
     packageManager) choices="pnpm" ;;
     --source|--prefix|--binary|--output|--config|--against) choices="" ;;
     *) case "$cmd" in
       completion) choices="bash zsh" ;;
       self) if (( n == 2 )); then choices="upgrade rollback"; else choices="--sha256 --prefix --yes --dry-run --json"; if [[ "$sub" == upgrade ]]; then choices="$choices --version --binary --offline"; fi; fi ;;
       config) if (( n == 2 )); then choices="list set reset"; else choices="modulePrefix git deploy templateSource packageManager"; fi ;;
       create) choices="--name --module --targets --preset --platforms --git --deploy --services --langfuse --api-url --source --template-version --sha256 --offline --config --skip-deps --dry-run --yes --non-interactive --json" ;;
       add) choices="api admin web mobile desktop agent --platforms --source --dry-run --yes --json" ;;
       reset-password) choices="--dry-run --yes --json" ;;
       setup) choices="--langfuse --reconfigure --mode --targets --infra --init-db --skip-deps --dry-run --yes --json" ;;
       doctor) choices="--targets --platforms --source --template-version --offline --json" ;;
       build|start|dev|verify) choices="--targets --platforms --dry-run --json"; if [[ "$cmd" == start ]]; then choices="$choices --verbose"; fi; if [[ "$cmd" == verify ]]; then choices="$choices --against"; fi ;;
       gen) if (( n == 2 )); then choices="model proto"; elif [[ "$sub" == proto ]]; then choices="--check --dry-run --json --targets --against"; else choices="--check --apply --dry-run --json"; fi ;;
       docker|infra) if (( n == 2 )); then if [[ "$cmd" == docker ]]; then choices="build push";else choices="up down";fi; elif [[ "$cmd" == infra ]]; then choices="--env --yes --dry-run --json"; else choices="--version --targets --yes --dry-run --json"; if [[ "$sub" == push ]]; then choices="$choices --registry"; fi; fi ;;
       status) choices="--env --dry-run --json" ;;
       deploy|rollback) choices="--env --version --dry-run --json --yes" ;;
       pack) choices="--source --output --json" ;;
       *) choices="--help --json" ;;
     esac ;;
   esac
 fi
 if [[ -n "$list" ]]; then
   if [[ "$cur" == *,* ]]; then prefix="${cur%,*},"; fi
   while read -r item; do
     if [[ ",$prefix" != *",$item,"* ]]; then choices="$choices $prefix$item"; fi
   done < <(echo "$list" | tr ' ' '\n')
 fi
` + tail
	return nil
}

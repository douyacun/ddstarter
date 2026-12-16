// 调试文档与 API 走同一个开发代理，多项目并行运行时不能跳转到默认端口。
function developmentProxy(target: string) {
  return Object.fromEntries(
    ['/api/', '/scalar/', '/swagger/', '/Knife4j/'].map((path) => [
      path,
      { target, changeOrigin: true },
    ]),
  );
}

const local = process.env.DDSTARTER_API_URL || 'http://127.0.0.1:8080';

export default {
  dev: developmentProxy(local),
  test: developmentProxy(process.env.DDSTARTER_API_URL || 'http://127.0.0.1:8001'),
  pre: developmentProxy(local),
};

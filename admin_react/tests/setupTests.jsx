import { defaultConfig } from 'antd/lib/theme/internal';

defaultConfig.hashed = false;

const localStorageMock = {
  getItem: jest.fn(),
  setItem: jest.fn(),
  removeItem: jest.fn(),
  clear: jest.fn(),
};

global.localStorage = localStorageMock;

Object.defineProperty(URL, 'createObjectURL', {
  writable: true,
  value: jest.fn(),
});

class Worker {
  constructor(stringUrl) {
    this.url = stringUrl;
    this.onmessage = () => {};
  }

  postMessage(msg) {
    this.onmessage(msg);
  }
}
if (typeof window !== 'undefined') {
  window.Worker = Worker;
  // ref: https://github.com/ant-design/ant-design/issues/18774
  if (!window.matchMedia) {
    Object.defineProperty(global.window, 'matchMedia', {
      writable: true,
      configurable: true,
      value: jest.fn((query) => ({
        matches: query.includes('max-width'),
        addListener: jest.fn(),
        removeListener: jest.fn(),
      })),
    });
  }
  const errorLog = console.error;
  Object.defineProperty(global.window.console, 'error', {
    writable: true,
    configurable: true,
    value: (...rest) => {
      const logStr = rest.join('');
      if (
        logStr.includes(
          'Warning: An update to %s inside a test was not wrapped in act(...)',
        )
      ) {
        return;
      }
      errorLog(...rest);
    },
  });
}

// Node 单测只加载语言包，避免加载后台布局和浏览器插件。
if (typeof window === 'undefined') {
  const messages = jest.requireActual('../src/locales/zh-CN').default;
  jest.setMock('@/i18n', { msg: (id) => messages[id] });
}

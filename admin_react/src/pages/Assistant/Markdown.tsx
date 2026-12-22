import { useIntl } from '@umijs/max';
import { msg } from '@/i18n';
import XMarkdown, { type ComponentProps } from '@ant-design/x-markdown';
import { Typography } from 'antd';
import hljs from 'highlight.js/lib/core';
import javascript from 'highlight.js/lib/languages/javascript';
import typescript from 'highlight.js/lib/languages/typescript';
import go from 'highlight.js/lib/languages/go';
import python from 'highlight.js/lib/languages/python';
import sql from 'highlight.js/lib/languages/sql';
import json from 'highlight.js/lib/languages/json';
import bash from 'highlight.js/lib/languages/bash';
import 'highlight.js/styles/github.css';
import styles from './index.less';

const languages = { javascript, typescript, go, python, sql, json, bash };
for (const [name, grammar] of Object.entries(languages))
  hljs.registerLanguage(name, grammar);

// 仅插入高亮器转义生成的标记，未知语言直接交给 React 输出文本。
function CodeBlock({ block, lang, children }: ComponentProps) {
  useIntl();
  if (!block) return <code>{children}</code>;
  const text = String(children ?? '');
  const language = lang?.split(/\s/)[0]?.toLowerCase();
  const html =
    language && hljs.getLanguage(language)
      ? hljs.highlight(text, { language }).value
      : null;
  return (
    <code className={styles.code}>
      <span>
        {language || 'text'}
        <Typography.Text
          copyable={{ text, tooltips: [msg('chat.copyCode'), msg('common.copied')] }}
        />
      </span>
      {html ? <span dangerouslySetInnerHTML={{ __html: html }} /> : text}
    </code>
  );
}
const components = { code: CodeBlock };
const config = { renderer: { image: () => '' } };
const sanitize = {
  FORBID_TAGS: [
    'img',
    'video',
    'audio',
    'source',
    'svg',
    'iframe',
    'style',
    'object',
    'embed',
    'form',
  ],
  FORBID_ATTR: ['style', 'src', 'srcset'],
};
// 模型回复只展示 Markdown，交互组件仍走原有 A2UI 白名单。
export default function Markdown({ text }: { text: string }) {
  return (
    <XMarkdown
      config={config}
      escapeRawHtml
      dompurifyConfig={sanitize}
      components={components}
      content={text}
    />
  );
}

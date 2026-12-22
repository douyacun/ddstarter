import { msg } from '@/i18n';
import { account } from '@/services/system/rpc';

/** 记住登录页的账号输入，不保存密码。 */
export function setUsername(username: string) {
  localStorage.setItem('username', username);
}

/** 读取上次登录名，未保存时返回 null。 */
export function getUsername(): string | null {
  return localStorage.getItem('username');
}

/** 递归转换树控件数据，自定义转换器同时应用于子节点。 */
export function convertTreeData<T>(
  data: T[],
  convertT?: (item: T) => {
    id: string;
    name: string;
    parent_id?: string;
    disabled?: boolean;
    children: T[];
  },
): API.TreeItem[] {
  const treeData: API.TreeItem[] = [];
  data.forEach((item) => {
    const dataItem = convertT
      ? convertT(item)
      : (item as {
          id: string;
          name: string;
          parent_id?: string;
          disabled?: boolean;
          children: T[];
        });

    const treeItem: API.TreeItem = {
      id: dataItem.id,
      key: dataItem.id,
      title: dataItem.name,
      value: dataItem.id,
      label: dataItem.name,
      parent_id: dataItem.parent_id,
      children: dataItem.children
        ? convertTreeData(dataItem.children, convertT)
        : [],
    };

    if (dataItem.disabled) {
      treeItem.disabled = dataItem.disabled!;
    }
    treeData.push(treeItem);
  });
  return treeData;
}

let publicKeyPromise: Promise<CryptoKey> | undefined;

/** 复用正在加载的公钥，失败后允许重新请求。 */
function loadPublicKey(): Promise<CryptoKey> {
  if (!publicKeyPromise) {
    publicKeyPromise = account.getPublicKey({}).then(async ({ publicKey: pem }) => {
      if (!pem) throw new Error(msg('errors.publicKey'));
      const der = Uint8Array.from(
        atob(pem.replace(/-----[^-]+-----|\s/g, '')),
        (char) => char.charCodeAt(0),
      );
      return crypto.subtle.importKey(
        'spki',
        der,
        { name: 'RSA-OAEP', hash: 'SHA-256' },
        false,
        ['encrypt'],
      );
    });
  }
  return publicKeyPromise.catch((error) => { publicKeyPromise = undefined; throw error; });
}

/** 使用服务端公钥加密输入并输出 Base64 密文。 */
export async function encryptPassword(password: string): Promise<string> {
  const encrypted = await crypto.subtle.encrypt(
    { name: 'RSA-OAEP' },
    await loadPublicKey(),
    new TextEncoder().encode(password),
  );
  let binary = '';
  for (const byte of new Uint8Array(encrypted))
    binary += String.fromCharCode(byte);
  return btoa(binary);
}

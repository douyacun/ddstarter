import { request } from 'umi';

/**
 * The function sets the username in the local storage.
 * @param {string} username - A string representing the username that needs to be set.
 */
export function setUsername(username: string) {
  localStorage.setItem('username', username);
}

/**
 * The function `getUsername` returns the value of the 'username' key from the localStorage, or null if
 * it doesn't exist.
 * @returns a string value or null.
 */
export function getUsername(): string | null {
  return localStorage.getItem('username');
}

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

function loadPublicKey(): Promise<CryptoKey> {
  if (!publicKeyPromise) {
    publicKeyPromise = request<{ data?: { public_key?: string } }>(
      '/api/v1/login/public-key',
    ).then(async (result: { data?: { public_key?: string } }) => {
      const pem = result.data?.public_key;
      if (!pem) throw new Error('登录公钥不存在');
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
  return publicKeyPromise as Promise<CryptoKey>;
}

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

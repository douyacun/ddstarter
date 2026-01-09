// @ts-ignore
/* eslint-disable */
import {request} from 'umi';

export async function fetchMembers(params: API.PaginationParam, options?: { [key: string]: any }) {
  return request<API.ResponseResult<API.Member[]>>('/api/v1/members', {
    method: 'GET',
    params: {
      current: '1',
      pageSize: '10',
      ...params,
    },
    ...(options || {}),
  });
}

export async function addMember(body: API.Member, options?: { [key: string]: any }) {
  return request<API.ResponseResult<API.Member>>('/api/v1/members', {
    method: 'POST',
    data: body,
    ...(options || {}),
  });
}

export async function getMember(id: number, options?: { [key: string]: any }) {
  return request<API.ResponseResult<API.Member>>(`/api/v1/members/${id}`, {
    method: 'GET',
    ...(options || {}),
  });
}

export async function updateMember(id: number, body: API.Member, options?: { [key: string]: any }) {
  return request<API.ResponseResult<any>>(`/api/v1/members/${id}`, {
    method: 'PUT',
    data: body,
    ...(options || {}),
  });
}

export async function delMember(id: number, options?: { [key: string]: any }) {
  return request<API.ResponseResult<any>>(`/api/v1/members/${id}`, {
    method: 'DELETE',
    ...(options || {}),
  });
}

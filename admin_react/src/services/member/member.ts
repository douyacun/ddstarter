// @ts-ignore
/* eslint-disable */
import {request} from '@umijs/max';

/** 分页查询兼容会员接口，调用方可覆盖请求选项。 */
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

/** 使用兼容接口创建会员。 */
export async function addMember(body: API.Member, options?: { [key: string]: any }) {
  return request<API.ResponseResult<API.Member>>('/api/v1/members', {
    method: 'POST',
    data: body,
    ...(options || {}),
  });
}

/** 按会员编号读取详情。 */
export async function getMember(id: number, options?: { [key: string]: any }) {
  return request<API.ResponseResult<API.Member>>(`/api/v1/members/${id}`, {
    method: 'GET',
    ...(options || {}),
  });
}

/** 按会员编号提交资料变更。 */
export async function updateMember(id: number, body: API.Member, options?: { [key: string]: any }) {
  return request<API.ResponseResult<any>>(`/api/v1/members/${id}`, {
    method: 'PUT',
    data: body,
    ...(options || {}),
  });
}

/** 按会员编号调用兼容删除接口。 */
export async function delMember(id: number, options?: { [key: string]: any }) {
  return request<API.ResponseResult<any>>(`/api/v1/members/${id}`, {
    method: 'DELETE',
    ...(options || {}),
  });
}

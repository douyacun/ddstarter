package dao

import (
	pb "ddstarter/api_go/gen/system/v1"
	"testing"
)

// TestPageWindow 覆盖旧字段回退、显式空页、越界裁剪与批量角色选择。
func TestPageWindow(t *testing.T) {
	for _, tc := range []struct {
		name                string
		page                *pb.Page
		number, size, limit int32
		offset, count       int
	}{
		{"默认", nil, 0, 0, operationPageLimit, 0, 10},
		{"旧字段", nil, 3, 25, accountPageLimit, 50, 25},
		{"空页优先", &pb.Page{}, 3, 25, accountPageLimit, 0, 10},
		{"负值", &pb.Page{Number: -1, Size: -1}, 0, 0, operationPageLimit, 0, 10},
		{"运营上限", &pb.Page{Number: 3, Size: 101}, 0, 0, operationPageLimit, 200, 100},
		{"账号上限", &pb.Page{Number: 2, Size: 10001}, 1, 10, accountPageLimit, 10000, 10000},
		{"角色选择", nil, 1, 10000, accountPageLimit, 0, 10000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if offset, count := pageWindow(tc.page, tc.number, tc.size, tc.limit); offset != tc.offset || count != tc.count {
				t.Fatalf("得到 (%d,%d)，预期 (%d,%d)", offset, count, tc.offset, tc.count)
			}
		})
	}
}

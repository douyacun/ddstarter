package dao

import (
	pb "ddstarter/proto/gen/go/system/v1"
	"testing"
)

// TestPageWindow 覆盖显式空页、越界裁剪与批量角色选择。
func TestPageWindow(t *testing.T) {
	for _, tc := range []struct {
		name          string
		page          *pb.Page
		limit         int32
		offset, count int
	}{
		{"默认", nil, operationPageLimit, 0, 10},
		{"空页", &pb.Page{}, accountPageLimit, 0, 10},
		{"负值", &pb.Page{Number: -1, Size: -1}, operationPageLimit, 0, 10},
		{"运营上限", &pb.Page{Number: 3, Size: 101}, operationPageLimit, 200, 100},
		{"账号上限", &pb.Page{Number: 2, Size: 10001}, accountPageLimit, 10000, 10000},
		{"角色选择", &pb.Page{Number: 1, Size: 10000}, accountPageLimit, 0, 10000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if offset, count := pageWindow(tc.page, tc.limit); offset != tc.offset || count != tc.count {
				t.Fatalf("得到 (%d,%d)，预期 (%d,%d)", offset, count, tc.offset, tc.count)
			}
		})
	}
}

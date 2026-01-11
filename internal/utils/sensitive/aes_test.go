package sensitive

import "testing"

func TestAesGcmV1_Mask(t *testing.T) {
	type fields struct {
		Key []byte
	}
	type args struct {
		data     string
		maskType string
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   string
	}{
		// --- ID CARD 测试 ---
		{
			name:   "身份证-正常18位",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "110101199001011234", maskType: "id_card_num"},
			want:   "110***********1234",
		},
		{
			name:   "身份证-异常短字符串",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "12345", maskType: "id_card_num"},
			want:   "****",
		},

		// --- PHONE 测试 ---
		{
			name:   "手机号-标准11位",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "13812345678", maskType: "phone"},
			want:   "138****5678",
		},

		// --- NAME 测试 (涉及 Rune 中文处理) ---
		{
			name:   "姓名-两个字",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "张三", maskType: "name"},
			want:   "张*",
		},
		{
			name:   "姓名-三个字",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "李小龙", maskType: "name"},
			want:   "李*龙",
		},
		{
			name:   "姓名-四个字(复姓)",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "欧阳小锋", maskType: "name"},
			want:   "欧**锋",
		},

		// --- EMAIL 测试 ---
		{
			name:   "邮箱-普通格式",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "gemini@google.com", maskType: "email"},
			want:   "g******i@google.com",
		},
		{
			name:   "邮箱-短用户名",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "go@cn.com", maskType: "email"},
			want:   "*@cn.com",
		},
		{
			name:   "邮箱-非法格式",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "invalid-email", maskType: "email"},
			want:   "****",
		},

		// --- 边界与兜底测试 ---
		{
			name:   "空字符串",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "", maskType: "name"},
			want:   "",
		},
		{
			name:   "未知脱敏类型",
			fields: fields{Key: []byte("1234567890123456")},
			args:   args{data: "some-data", maskType: "unknown"},
			want:   "****",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &AesGcmV1{
				Key: tt.fields.Key,
			}
			if got := a.Mask(tt.args.data, tt.args.maskType); got != tt.want {
				t.Errorf("Mask() = %v, want %v", got, tt.want)
			}
		})
	}
}

package sensitive

import "testing"

func TestBcryptV1_Encrypt(t *testing.T) {
	type args struct {
		password string
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{
			name: "TestBcryptV1 Encrypt",
			args: args{
				"go-admin-prime",
			},
			want:    "",
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &BcryptV1{}
			got, err := b.Encrypt(tt.args.password)
			if (err != nil) != tt.wantErr {
				t.Errorf("EncryptPassword() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			t.Logf("EncryptPassword() got = %v", got)
		})
	}
}

func TestBcryptV1_Compare(t *testing.T) {
	type args struct {
		password string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "TestBcryptV1 Compare",
			args: args{
				"",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &BcryptV1{}
			if got := b.Mask(tt.args.password, ""); got != tt.want {
				t.Errorf("Hash() = %v, want %v", got, tt.want)
			}
		})
	}
}

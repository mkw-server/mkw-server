package records

import "fmt"

const UserLen = 0xc0

type User struct {
	data [UserLen]byte
}

func ParseUser(data []byte) (*User, error) {
	if len(data) != UserLen {
		return nil, fmt.Errorf("size mismatch (%d != %d)", len(data), UserLen)
	}

	return &User{
		data: [UserLen]byte(data),
	}, nil
}

package records

import "fmt"

const ItemLen = 0x8

type Item struct {
	data [ItemLen]byte
}

func ParseItem(data []byte) (*Item, error) {
	if len(data) != ItemLen {
		return nil, fmt.Errorf("size mismatch (%d != %d)", len(data), ItemLen)
	}

	return &Item{
		data: [ItemLen]byte(data),
	}, nil
}

func (i *Item) ReplayToBytes() []byte {
	return i.data[:]
}

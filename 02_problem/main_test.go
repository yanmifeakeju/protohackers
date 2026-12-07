package main

import (
	"encoding/binary"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"slices"
	"testing"
	"time"
)

func makePayload(op byte, v1, v2 int32) [9]byte {
	var data [9]byte
	data[0] = op
	binary.BigEndian.PutUint32(data[1:5], uint32(v1))
	binary.BigEndian.PutUint32(data[5:9], uint32(v2))
	return data
}

func TestDecode(t *testing.T) {
	tests := []struct {
		name     string
		input    [9]byte
		wantOp   byte
		wantVal1 int32
		wantVal2 int32
	}{
		{
			name:     "all zeros",
			input:    [9]byte{},
			wantOp:   0x00,
			wantVal1: 0,
			wantVal2: 0,
		},
		{
			name:     "positive values (418 and 1066291636)",
			input:    [9]byte{0x01, 0x00, 0x00, 0x01, 0xa2, 0x3f, 0x8e, 0x51, 0xb4},
			wantOp:   0x01,
			wantVal1: 418,
			wantVal2: 1066291636,
		},
		{
			name:     "negative ones (all 0xff bytes)",
			input:    [9]byte{0x02, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
			wantOp:   0x02,
			wantVal1: -1,
			wantVal2: -1,
		},
		{
			name:     "mixed positive and negative values",
			input:    makePayload(0x03, -42, 123456),
			wantOp:   0x03,
			wantVal1: -42,
			wantVal2: 123456,
		},
		{
			name:     "int32 min and max boundaries",
			input:    makePayload(0xff, math.MinInt32, math.MaxInt32),
			wantOp:   0xff,
			wantVal1: math.MinInt32,
			wantVal2: math.MaxInt32,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotOp, gotVal1, gotVal2 := decode(tc.input)
			if gotOp != tc.wantOp || gotVal1 != tc.wantVal1 || gotVal2 != tc.wantVal2 {
				t.Errorf("decode(%x) = (%q, %d, %d), want (%q, %d, %d)",
					tc.input, gotOp, gotVal1, gotVal2,
					tc.wantOp, tc.wantVal1, tc.wantVal2,
				)
			}
		})
	}
}

func TestStore(t *testing.T) {
	type item struct {
		ts, price int32
	}

	type query struct {
		minTime, maxTime, want int32
	}

	tests := []struct {
		name    string
		items   []item
		queries []query
	}{
		{
			name: "empty store",
			queries: []query{
				{math.MinInt32, math.MaxInt32, 0},
				{0, 0, 0},
			},
		},
		{
			name:  "single entry and inclusive boundaries",
			items: []item{{10, 123}},
			queries: []query{
				{10, 10, 123},
				{0, 10, 123},
				{10, 20, 123},
				{0, 9, 0},
				{11, 20, 0},
			},
		},
		{
			name:  "out of order inserts and range filtering",
			items: []item{{30, 400}, {10, 100}, {40, 800}, {20, 200}},
			queries: []query{
				{10, 40, 375},
				{20, 30, 300},
				{11, 39, 300},
				{21, 29, 0},
				{40, 10, 0},
			},
		},
		{
			name:  "negative timestamps and zero price",
			items: []item{{-20, 10}, {-10, 0}, {0, 20}, {10, 30}},
			queries: []query{
				{-20, -10, 5},
				{-10, 0, 10},
				{-10, -10, 0},
				{-20, 10, 15},
			},
		},
		{
			name:  "fractional means truncate toward zero",
			items: []item{{1, 1}, {2, 2}, {3, -4}, {4, -5}},
			queries: []query{
				{1, 2, 1},
				{3, 4, -4},
				{2, 3, -1},
				{1, 3, 0},
			},
		},
		{
			name:  "sum exceeds int32 bounds",
			items: []item{{1, math.MaxInt32}, {2, math.MaxInt32}, {3, math.MinInt32}, {4, math.MinInt32}},
			queries: []query{
				{1, 2, math.MaxInt32},
				{3, 4, math.MinInt32},
				{1, 4, 0},
			},
		},
		{
			name:  "int32 timestamp boundaries",
			items: []item{{math.MinInt32, -100}, {math.MaxInt32, 100}},
			queries: []query{
				{math.MinInt32, math.MinInt32, -100},
				{math.MaxInt32, math.MaxInt32, 100},
				{math.MinInt32, math.MaxInt32, 0},
			},
		},
		{
			name:  "duplicate timestamp replaces previous price",
			items: []item{{1, 10}, {2, 20}, {1, 30}},
			queries: []query{
				{1, 1, 30},
				{1, 2, 25},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var st store
			for _, item := range tc.items {
				st.insert(item.ts, item.price)
			}

			for _, q := range tc.queries {
				if got := st.query(q.minTime, q.maxTime); got != q.want {
					t.Errorf("query(%d, %d) = %d, want %d", q.minTime, q.maxTime, got, q.want)
				}
			}
		})
	}
}

func TestHandler(t *testing.T) {
	tests := []struct {
		name string
		data [][9]byte
		want []int32
	}{
		{
			name: "no messages",
		},
		{
			name: "inserts without queries",
			data: [][9]byte{
				makePayload('I', 10, 100),
				makePayload('I', 20, 200),
			},
		},
		{
			name: "query empty store",
			data: [][9]byte{makePayload('Q', math.MinInt32, math.MaxInt32)},
			want: []int32{0},
		},
		{
			name: "interleaved inserts and queries",
			data: [][9]byte{
				makePayload('Q', 0, 100),
				makePayload('I', 10, 100),
				makePayload('Q', 0, 100),
				makePayload('I', 30, 400),
				makePayload('I', 20, 200),
				makePayload('Q', 10, 30),
				makePayload('Q', 20, 30),
				makePayload('Q', 10, 10),
				makePayload('Q', 11, 19),
				makePayload('Q', 30, 10),
			},
			want: []int32{0, 100, 233, 300, 100, 0, 0},
		},
		{
			name: "signed values and fractional means",
			data: [][9]byte{
				makePayload('I', -20, -4),
				makePayload('I', -10, -5),
				makePayload('I', 0, 0),
				makePayload('I', 10, 2),
				makePayload('Q', -20, -10),
				makePayload('Q', -10, 10),
				makePayload('Q', 0, 10),
			},
			want: []int32{-4, -1, 1},
		},
		{
			name: "int32 boundaries and sum overflow protection",
			data: [][9]byte{
				makePayload('I', math.MinInt32, math.MaxInt32),
				makePayload('I', -1, math.MaxInt32),
				makePayload('I', 1, math.MinInt32),
				makePayload('I', math.MaxInt32, math.MinInt32),
				makePayload('Q', math.MinInt32, -1),
				makePayload('Q', 1, math.MaxInt32),
				makePayload('Q', math.MinInt32, math.MaxInt32),
			},
			want: []int32{math.MaxInt32, math.MinInt32, 0},
		},
		{
			name: "duplicate timestamp replaces previous price",
			data: [][9]byte{
				makePayload('I', 1, 10),
				makePayload('I', 2, 20),
				makePayload('Q', 1, 2),
				makePayload('I', 1, 30),
				makePayload('Q', 1, 1),
				makePayload('Q', 1, 2),
			},
			want: []int32{15, 30, 25},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			serverConn, clientConn := net.Pipe()
			done := make(chan struct{})
			go func() {
				defer close(done)
				handle(serverConn)
			}()

			// Closing our end must make handle see EOF and return. Waiting
			// for it proves that, and keeps the goroutine from outliving
			// the test.
			t.Cleanup(func() {
				clientConn.Close()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					serverConn.Close()
					t.Error("handler did not return after the client closed")
				}
			})

			if err := clientConn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatalf("set deadline failed: %v", err)
			}

			var got []int32

			for _, d := range tc.data {
				if _, err := clientConn.Write(d[:]); err != nil {
					t.Fatalf("write failed: %v", err)
				}

				if d[0] == 'Q' {
					var buf [4]byte
					_, err := io.ReadFull(clientConn, buf[:])
					if err != nil {
						t.Fatalf("read failed: %v", err)
					}

					got = append(got, int32(binary.BigEndian.Uint32(buf[:])))
				}
			}

			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestStoreMatchesScan(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var st store
	want := map[int32]int32{}

	for range 2000 {
		ts, price := r.Int32N(200)-100, r.Int32()-math.MaxInt32/2
		st.insert(ts, price)
		want[ts] = price

		minTime, maxTime := r.Int32N(240)-120, r.Int32N(240)-120
		var sum, count int64
		for ts, price := range want {
			if ts >= minTime && ts <= maxTime {
				sum += int64(price)
				count++
			}
		}
		var mean int32
		if count > 0 {
			mean = int32(sum / count)
		}

		if got := st.query(minTime, maxTime); got != mean {
			t.Fatalf("query(%d, %d) = %d, want %d", minTime, maxTime, got, mean)
		}
	}
}

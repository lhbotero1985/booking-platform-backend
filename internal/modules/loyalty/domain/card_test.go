package domain

import (
	"errors"
	"testing"
	"time"
)

func TestCardAddStamp(t *testing.T) {
	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)
	var c Card
	got := 0
	for range 12 {
		got += c.AddStamp(5, now)
	}
	if got != 2 || c.Stamps != 2 || c.TotalStamps != 12 || !c.UpdatedAt.Equal(now) {
		t.Errorf("12 stamps with 5 required: rewards=%d card=%+v", got, c)
	}
}

func TestCardSettle(t *testing.T) {
	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)
	c := Card{Stamps: 7, TotalStamps: 7}
	if n := c.Settle(10, now); n != 0 || c.Stamps != 7 {
		t.Errorf("not reached: n=%d %+v", n, c)
	}
	if n := c.Settle(3, now); n != 2 || c.Stamps != 1 || c.TotalStamps != 7 {
		t.Errorf("lowered to 3: n=%d %+v", n, c)
	}
	if n := c.Settle(0, now); n != 0 {
		t.Errorf("invalid required: %d", n)
	}
}

func TestCardRemoveStamp(t *testing.T) {
	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)
	c := Card{Stamps: 1, TotalStamps: 4}
	if err := c.RemoveStamp(now); err != nil || c.Stamps != 0 || c.TotalStamps != 3 || !c.UpdatedAt.Equal(now) {
		t.Fatalf("remove: %+v %v", c, err)
	}
	if err := c.RemoveStamp(now); !errors.Is(err, ErrNoStamps) || c.TotalStamps != 3 {
		t.Fatalf("empty card: %+v %v", c, err)
	}
}

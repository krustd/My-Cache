package main

import "time"

var wheelConfig = []time.Duration{
	100 * time.Millisecond,
	time.Second,
	time.Minute,
}

type wheelSlot struct {
	head *item
}

type wheelLevel struct {
	tickNanos int64
	slots     []wheelSlot
	lastTick  int64
}

type timeWheel struct {
	levels []wheelLevel
}

func newTimeWheel(now int64) *timeWheel {
	levels := make([]wheelLevel, len(wheelConfig))
	for i, tick := range wheelConfig {
		tickNanos := int64(tick)
		levels[i] = wheelLevel{
			tickNanos: tickNanos,
			slots:     make([]wheelSlot, 256),
			lastTick:  now / tickNanos,
		}
	}
	return &timeWheel{levels: levels}
}

func (w *timeWheel) add(it *item, now int64) {
	if it.expireAt <= 0 {
		return
	}

	levelIdx := w.levelFor(it.expireAt - now)
	level := &w.levels[levelIdx]
	slotIdx := int((it.expireAt / level.tickNanos) % int64(len(level.slots)))
	slot := &level.slots[slotIdx]

	it.level = levelIdx
	it.slot = slotIdx
	it.prev = nil
	it.next = slot.head
	if slot.head != nil {
		slot.head.prev = it
	}
	slot.head = it
}

func (w *timeWheel) remove(it *item) {
	if it.level < 0 || it.slot < 0 {
		return
	}

	level := &w.levels[it.level]
	slot := &level.slots[it.slot]
	if it.prev != nil {
		it.prev.next = it.next
	} else {
		slot.head = it.next
	}
	if it.next != nil {
		it.next.prev = it.prev
	}
	it.prev = nil
	it.next = nil
	it.level = -1
	it.slot = -1
}

func (w *timeWheel) levelFor(delay int64) int {
	if delay <= 0 {
		return 0
	}
	for i, level := range w.levels {
		span := level.tickNanos * int64(len(level.slots))
		if delay < span {
			return i
		}
	}
	return len(w.levels) - 1
}

func (w *timeWheel) advance(now int64, onExpired func(*item)) int {
	removed := 0
	for levelIdx := range w.levels {
		level := &w.levels[levelIdx]
		nowTick := now / level.tickNanos
		if nowTick <= level.lastTick {
			continue
		}

		steps := nowTick - level.lastTick
		if steps > int64(len(level.slots)) {
			steps = int64(len(level.slots))
		}

		for tick := nowTick - steps + 1; tick <= nowTick; tick++ {
			slotIdx := int(tick % int64(len(level.slots)))
			head := level.slots[slotIdx].head
			level.slots[slotIdx].head = nil

			for head != nil {
				next := head.next
				head.prev = nil
				head.next = nil
				head.level = -1
				head.slot = -1

				if head.expired(now) {
					onExpired(head)
					removed++
				} else {
					w.add(head, now)
				}
				head = next
			}
		}
		level.lastTick = nowTick
	}
	return removed
}

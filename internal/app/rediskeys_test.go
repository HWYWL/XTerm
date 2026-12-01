package app

import (
	"testing"

	"finallyshell/internal/redis"
)

func TestParseRedisScan(t *testing.T) {
	reply := redis.Reply{Kind: redis.Array, Items: []redis.Reply{
		{Kind: redis.Bulk, Str: "12"},
		{Kind: redis.Array, Items: []redis.Reply{{Kind: redis.Bulk, Str: "a"}, {Kind: redis.Bulk, Str: "b"}}},
	}}
	cursor, keys := parseRedisScan(reply)
	if cursor != "12" || len(keys) != 2 || keys[0] != "a" || keys[1] != "b" {
		t.Fatalf("scan = %q, %q", cursor, keys)
	}
	if cursor, keys := parseRedisScan(redis.Reply{}); cursor != "0" || keys != nil {
		t.Errorf("empty scan = %q, %q", cursor, keys)
	}
}

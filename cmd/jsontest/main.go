package main

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"

	"biligo/internal/bili"
)

func main() {
	page := &bili.SearchPage{
		Results: []bili.VideoResult{
			{BVID: "BV1", Title: "t", Cover: "c", UPName: "u", UPMid: 5, Duration: "1:00", View: 10, Danmaku: 2, PubDate: 123, Description: "d"},
		},
		Page: 1, PageSize: 30, Total: 1000, TotalPages: 34,
	}
	opts := json.JoinOptions(
		jsonv1.FormatDurationAsNano(true),
		jsontext.EscapeForJS(true),
	)
	b, err := json.Marshal(page, opts)
	if err != nil {
		panic(err)
	}
	fmt.Println("MYGO-STYLE JSON:")
	fmt.Println(string(b))

	// Also plain v1 for comparison
	b1, _ := jsonv1.Marshal(page)
	fmt.Println("PLAIN V1 JSON:")
	fmt.Println(string(b1))
}
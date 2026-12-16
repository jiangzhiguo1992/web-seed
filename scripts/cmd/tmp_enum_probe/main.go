package main

import (
	"fmt"

	"go.yaml.in/yaml/v4"
)

func main() {
	var v map[string]any
	if err := yaml.Unmarshal([]byte("enum: [off, none, None, Bearer, true, false]\n"), &v); err != nil {
		panic(err)
	}
	for _, x := range v["enum"].([]any) {
		fmt.Printf("%T %#v\n", x, x)
	}
}

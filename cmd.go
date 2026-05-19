package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/ricochhet/hgl/pkg/hgl"
)

type command struct {
	name    string
	minArgs int
	desc    string
	run     func(args []string) error
}

func register(commands []command) map[string]command {
	m := make(map[string]command, len(commands))
	for _, c := range commands {
		m[c.name] = c
	}

	return m
}

func (c *command) usage() string {
	return fmt.Sprintf("%s %s", c.name, c.desc)
}

func decodeidxCmd(args []string) error {
	idx, err := hgl.ReadIndex(args[0])
	if err != nil {
		return err
	}

	return hgl.WriteIndexJSON(idx, args[1])
}

func encodeidxCmd(args []string) error {
	idx, err := hgl.ReadIndexJSON(args[0])
	if err != nil {
		return err
	}

	return hgl.WriteIndex(idx, args[1])
}

func unpackCmd(args []string) error {
	idxBytes, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}

	datBytes, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}

	a, err := hgl.Open(idxBytes, datBytes, nil)
	if err != nil {
		return err
	}

	return a.Extract(args[2])
}

func packCmd(args []string) error {
	idx, err := hgl.ReadIndex(args[0])
	if err != nil {
		return err
	}

	a := &hgl.Archive{Index: idx, Files: make(map[string][]byte)}
	a.LoadFromDir(args[1])

	idxBytes, datBytes, err := a.Pack()
	if err != nil {
		return err
	}

	if err := os.WriteFile(args[0], idxBytes, 0o644); err != nil {
		return err
	}

	if err := os.WriteFile(args[2], datBytes, 0o644); err != nil {
		return err
	}

	return nil
}

func packwithidxCmd(args []string) error {
	lr := hgl.DefaultLocaleRegistry()

	a, err := hgl.BuildFromDir(args[0], lr, nil)
	if err != nil {
		return err
	}

	idxBytes, datBytes, err := a.Pack()
	if err != nil {
		return err
	}

	if err := os.WriteFile(args[1], idxBytes, 0o644); err != nil {
		return err
	}

	if err := os.WriteFile(args[2], datBytes, 0o644); err != nil {
		return err
	}

	return nil
}

func unpackfromfileCmd(args []string) error {
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}

	var p hgl.Patches
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}

	for _, patch := range p.Patches {
		log.Printf("Unpacking: %s + %s\n", patch.Idx, patch.Dat)

		idxBytes, err := os.ReadFile(patch.Idx)
		if err != nil {
			return err
		}

		datBytes, err := os.ReadFile(patch.Dat)
		if err != nil {
			return err
		}

		a, err := hgl.Open(idxBytes, datBytes, nil)
		if err != nil {
			return err
		}

		if err := a.Extract(args[1]); err != nil {
			return err
		}
	}

	return nil
}

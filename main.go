package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"time"
)

//go:embed web/*
var assets embed.FS

func parse(input io.Reader) (Config, error) {
	var config Config
	const maxBytes = 65536
	data, err := io.ReadAll(io.LimitReader(input, maxBytes+1))
	if err != nil {
		return config, err
	}
	if len(data) > maxBytes {
		return config, errors.New("use a JSON file of at most 64 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return config, err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return config, errors.New("supply exactly one JSON object")
	}
	return config, nil
}

func router() http.Handler {
	web, err := fs.Sub(assets, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/plan", func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		tariff := query.Get("tariff")
		if tariff == "" {
			tariff = "peak"
		}
		efficiency, capacity := 90, 2400
		var problem error
		for key, target := range map[string]*int{"efficiency": &efficiency, "capacity": &capacity} {
			if raw := query.Get(key); raw != "" {
				if value, err := strconv.Atoi(raw); err == nil {
					*target = value
				} else {
					problem = fmt.Errorf("provide whole-number %s", key)
				}
			}
		}
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		var report Report
		if problem == nil {
			var config Config
			config, problem = sample(tariff, efficiency, capacity)
			if problem == nil {
				report, problem = optimize(config)
			}
		}
		if problem != nil {
			writer.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(writer).Encode(map[string]string{"error": problem.Error()})
			return
		}
		_ = json.NewEncoder(writer).Encode(report)
	})
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Cache-Control", "no-store")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		mux.ServeHTTP(writer, request)
	})
}

func run(args []string, output io.Writer) error {
	if len(args) < 1 || len(args) > 2 {
		return errors.New("use demo [peak|flat], plan FILE, or serve [PORT]")
	}
	choice := ""
	if len(args) == 2 {
		choice = args[1]
	}
	var config Config
	var err error
	switch args[0] {
	case "demo":
		if choice == "" {
			choice = "peak"
		}
		config, err = sample(choice, 90, 2400)
	case "plan":
		info, err := os.Stat(choice)
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("choose a regular JSON file")
		}
		file, err := os.Open(choice)
		if err != nil {
			return err
		}
		defer file.Close()
		config, err = parse(file)
		if err != nil {
			return err
		}
	case "serve":
		if choice == "" {
			choice = "8214"
		}
		port, err := strconv.Atoi(choice)
		if err != nil || port < 1 || port > 65535 {
			return errors.New("choose a port from 1 to 65535")
		}
		address := fmt.Sprintf("127.0.0.1:%d", port)
		server := http.Server{Addr: address, Handler: router(), ReadHeaderTimeout: 3 * time.Second}
		fmt.Fprintln(output, "PowerShift is available at http://"+address+"/")
		return server.ListenAndServe()
	default:
		return errors.New("choose demo, plan, or serve")
	}
	if err != nil {
		return err
	}
	report, err := optimize(config)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "PowerShift:", err)
		os.Exit(1)
	}
}

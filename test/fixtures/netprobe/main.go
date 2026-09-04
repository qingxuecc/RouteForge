// netprobe is an offline, static Docker test image and namespace traffic probe.
package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

const payload = "routeforge-m44"

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: netprobe serve|probe tcp|udp address")
		os.Exit(2)
	}
	var err error
	if os.Args[1] == "serve" {
		err = serve(os.Args[2], os.Args[3])
	} else if os.Args[1] == "probe" {
		err = probe(os.Args[2], os.Args[3])
	} else {
		err = fmt.Errorf("unknown command")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func serve(protocol, address string) error {
	if protocol == "tcp" {
		server := &http.Server{Addr: address, ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Connection", "close")
			fmt.Fprint(w, payload)
		})}
		return server.ListenAndServe()
	}
	if protocol != "udp" {
		return fmt.Errorf("unknown protocol")
	}
	connection, err := net.ListenPacket("udp4", address)
	if err != nil {
		return err
	}
	defer connection.Close()
	buffer := make([]byte, 128)
	for {
		n, peer, err := connection.ReadFrom(buffer)
		if err != nil {
			return err
		}
		if string(buffer[:n]) == payload {
			if _, err := connection.WriteTo(buffer[:n], peer); err != nil {
				return err
			}
		}
	}
}

func probe(protocol, address string) error {
	if protocol == "tcp" {
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		response, err := client.Get("http://" + address)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(io.LimitReader(response.Body, 128))
		if err == nil && string(body) != payload {
			err = fmt.Errorf("unexpected TCP response")
		}
		return err
	}
	if protocol != "udp" {
		return fmt.Errorf("unknown protocol")
	}
	connection, err := net.DialTimeout("udp4", address, time.Second)
	if err != nil {
		return err
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(time.Second)); err != nil {
		return err
	}
	if _, err := connection.Write([]byte(payload)); err != nil {
		return err
	}
	buffer := make([]byte, 128)
	n, err := connection.Read(buffer)
	if err == nil && string(buffer[:n]) != payload {
		err = fmt.Errorf("unexpected UDP response")
	}
	return err
}

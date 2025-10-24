package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/pgElephant/pgControlPlane/agent"
)

func main() {
	addr := flag.String("addr", ":9090", "agent listen address")
	flag.Parse()
	// attempt registration with control-plane if configured
	go func() {
		cp := os.Getenv("PGCP_ADDR")
		nodeID := os.Getenv("PGCP_NODE_ID")
		if cp != "" && nodeID != "" {
			// try a few times
			url := cp + "/api/v1/agents/register"
			body := map[string]string{"node_id": nodeID, "addr": "http://" + getHostname() + *addr}
			b, _ := json.Marshal(body)
			client := &http.Client{Timeout: 3 * time.Second}
			for i := 0; i < 5; i++ {
				resp, err := client.Post(url, "application/json", bytes.NewReader(b))
				if err == nil && resp.StatusCode < 300 {
					log.Printf("agent: registered with control-plane at %s", cp)
					resp.Body.Close()
					break
				}
				time.Sleep(500 * time.Millisecond)
			}

			// keep heartbeating after registration
			if cp != "" && nodeID != "" {
				go func() {
					hbURL := cp + "/api/v1/agents/heartbeat"
					hbBody := map[string]string{"node_id": nodeID, "addr": "http://" + getHostname() + *addr}
					hbBytes, _ := json.Marshal(hbBody)
					client := &http.Client{Timeout: 2 * time.Second}
					for {
						resp, err := client.Post(hbURL, "application/json", bytes.NewReader(hbBytes))
						if err == nil {
							resp.Body.Close()
						}
						time.Sleep(15 * time.Second)
					}
				}()
			}
		}
	}()

	if err := agent.StartAgent(*addr); err != nil {
		log.Fatalf("agent failed: %v", err)
	}
}

func getHostname() string {
	h, _ := os.Hostname()
	return h
}

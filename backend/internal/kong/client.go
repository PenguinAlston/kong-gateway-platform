package kong

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

type KongService struct {
	ID       string `json:"id,omitepty"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Path     string `json:"path"`
}

type KongRoute struct {
	ID        string   `json:"id,omitepty"`
	Name      string   `json:"name"`
	Service   string   `json:"service"`
	Paths     []string `json:"paths"`
	Methods   []string `json:"methods"`
	StripPath bool     `json:"strip_path"`
}

type KongConsumer struct {
	ID       string `json:"id,omitepty"`
	Username string `json:"username"`
}

type KongKeyAuth struct {
	Key string `json:"key"`
}

func (c *Client) CreateService(s KongService) (*KongService, error) {
	return post[KongService](c, "/services", s)
}

func (c *Client) DeleteService(id string) error {
	return del(c, "/services/"+id)
}

func (c *Client) CreateRoute(r KongRoute) (*KongRoute, error) {
	return post[KongRoute](c, "/routes", r)
}

func (c *Client) DeleteRoute(id string) error {
	return del(c, "/routes/"+id)
}

func (c *Client) CreateConsumer(username string) (*KongConsumer, error) {
	return post[KongConsumer](c, "/consumers", KongConsumer{Username: username})
}

func (c *Client) CreateKeyAuth(consumer string, key string) (*KongKeyAuth, error) {
	return post[KongKeyAuth](c, "/consumers/"+consumer+"/key-auth", KongKeyAuth{Key: key})
}

func (c *Client) DeleteKeyAuth(consumer, key string) error {
	return del(c, "/consumers/"+consumer+"/key-auth/"+key)
}

func (c *Client) EnablePlugin(routeID, name string, config map[string]interface{}) error {
	payload := map[string]interface{}{
		"name":   name,
		"route":  map[string]string{"id": routeID},
		"config": config,
	}
	_, err := post[map[string]interface{}](c, "/plugins", payload)
	return err
}

func post[T any](c *Client, path string, body interface{}) (*T, error) {
	b, _ := json.Marshal(body)
	resp, err := c.httpClient.Post(c.baseURL+path, "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("kong error %d: %s", resp.StatusCode, string(msg))
	}
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

func del(c *Client, path string) error {
	req, err := http.NewRequest(http.MethodDelete, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("kong error %d: %s", resp.StatusCode, string(msg))
	}
	return nil
}

package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

const infraiBaseURL = "https://api.infrai.cc/v1"

// canonical capability: infrai.image.resize

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error apiError        `json:"error"`
}

type infraiClient struct {
	key    string
	client *http.Client
}

func newInfraiClient() (*infraiClient, error) {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		return nil, errors.New("INFRAI_API_KEY is required")
	}
	return &infraiClient{key: key, client: &http.Client{Timeout: 30 * time.Second}}, nil
}

func (c *infraiClient) call(method, endpoint string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequest(method, infraiBaseURL+endpoint, strings.NewReader(string(payload)))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Content-Type", "application/json")
		res, err := c.client.Do(req)
		if err != nil {
			return err
		}
		var env envelope
		decodeErr := json.NewDecoder(res.Body).Decode(&env)
		res.Body.Close()
		if decodeErr != nil {
			return decodeErr
		}
		if !env.OK {
			if res.StatusCode == http.StatusTooManyRequests && attempt < 3 {
				delay := time.Duration(1<<attempt) * 250 * time.Millisecond
				time.Sleep(delay)
				continue
			}
			return fmt.Errorf("infrai %s: %s", env.Error.Code, env.Error.Message)
		}
		if out != nil {
			return json.Unmarshal(env.Data, out)
		}
		return nil
	}
	return errors.New("request retry budget exhausted")
}

func (c *infraiClient) prepareBucket(bucket string) error {
	return c.call("POST", "/storage/bucket/create", map[string]string{"name": bucket}, nil)
}

func (c *infraiClient) putObject(bucket, key, content string) error {
	return c.call("PUT", "/storage/object/put/"+pathEscape(bucket)+"/"+pathEscape(key), map[string]string{
		"data_base64": content, "content_type": "image/jpeg",
	}, nil)
}

func (c *infraiClient) convert(content, format, key string) error {
	return c.call("POST", "/image/resize", map[string]any{
		"image": content, "fit": "contain", "enlarge": false,
		"format": format, "store": key,
	}, nil)
}

func pathEscape(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "%", "%25"), "/", "%2F")
}

type appointmentUpload struct {
	AppointmentID string `json:"appointment_id"`
	Filename      string `json:"filename"`
	Format        string `json:"format"`
	DataBase64    string `json:"data_base64"`
}

type uploadResult struct {
	AppointmentID string `json:"appointment_id"`
	ObjectKey     string `json:"object_key"`
	Format        string `json:"format"`
	Notification  string `json:"notification"`
}

func handleUpload(c *infraiClient, bucket string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var in appointmentUpload
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if in.AppointmentID == "" || in.Filename == "" || in.DataBase64 == "" {
			http.Error(w, "appointment_id, filename, and data_base64 are required", http.StatusBadRequest)
			return
		}
		if _, err := base64.StdEncoding.DecodeString(in.DataBase64); err != nil {
			http.Error(w, "data_base64 must be valid", http.StatusBadRequest)
			return
		}
		format := strings.ToLower(in.Format)
		if format != "webp" && format != "avif" {
			format = "webp"
		}
		key := "appointments/" + in.AppointmentID + "/" + strings.TrimSuffix(path.Base(in.Filename), path.Ext(in.Filename)) + "." + format
		if err := c.putObject(bucket, key, in.DataBase64); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if err := c.convert(in.DataBase64, format, key); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(uploadResult{
			AppointmentID: in.AppointmentID,
			ObjectKey:     key,
			Format:        format,
			Notification:  "appointment media converted and stored",
		})
	}
}

func main() {
	c, err := newInfraiClient()
	if err != nil {
		log.Fatal(err)
	}
	bucket := os.Getenv("INFRAI_BUCKET")
	if bucket == "" {
		bucket = "healthtech-uploads"
	}
	if err := c.prepareBucket(bucket); err != nil {
		log.Fatal(err)
	}
	http.HandleFunc("/appointments/upload", handleUpload(c, bucket))
	log.Printf("listening on :8080, bucket %s", bucket)
	log.Fatal(http.ListenAndServe(":8080", nil))
}

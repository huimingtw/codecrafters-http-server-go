package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
)

var directory string

type Headers string

const (
	ContentLength   Headers = "content-length"
	ContentType     Headers = "content-type"
	ContentEncoding Headers = "content-encoding"
	UserAgent       Headers = "user-agent"
	AcceptEncoding  Headers = "accept-encoding"
	Connection      Headers = "connection"
)

var supportedEncodings = []string{"gzip"}

func main() {
	for i, arg := range os.Args {
		if arg == "--directory" && i+1 < len(os.Args) {
			directory = os.Args[i+1]
		}
	}

	fmt.Println("Logs from your program will appear here!")

	l, err := net.Listen("tcp", "0.0.0.0:4221")
	if err != nil {
		fmt.Println("Failed to bind to port 4221")
		os.Exit(1)
	}

	for {
		conn, err := l.Accept()
		if err != nil {
			fmt.Println("Error accepting connection: ", err.Error())
			os.Exit(1)
		}
		go handleConn(conn)
	}
}

func handleConn(conn net.Conn) {
	defer conn.Close()

	reader := bufio.NewReader(conn)
	for {
		shouldContinue := handleRead(reader, conn)
		if !shouldContinue {
			break
		}
	}
}

func handleRead(reader *bufio.Reader, conn net.Conn) bool {
	lines := []string{}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				return false
			}
			conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			return false
		} else if line == "\r\n" {
			break
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return false
	}

	requestLine, headerLines := lines[0], lines[1:]
	request, err := parseRequest(requestLine)
	if err != nil {
		conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return false
	}

	method, path := request["method"], request["path"]
	headers := parseHeaders(headerLines)
	contentLength := headers[string(ContentLength)]
	var body []byte
	if contentLength != "" {
		length, err := strconv.Atoi(contentLength)
		if err != nil || length < 0 {
			conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			return false
		}
		body = make([]byte, length)
		_, err = io.ReadFull(reader, body)
		if err != nil {
			conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			return false
		}
	}

	encoding := ""
	if headers[string(AcceptEncoding)] != "" {
		encoding = handleEncoding(headers[string(AcceptEncoding)])
	}

	switch method {
	case "GET":
		handleGet(conn, path, headers, encoding)
	case "POST":
		handlePost(conn, path, headers, body)
	default:
		conn.Write([]byte("HTTP/1.1 405 Method Not Allowed\r\n\r\n"))
	}

	// http 1.1 defaults to keep-alive unless Connection: close is specified
	if strings.ToLower(headers[string(Connection)]) == "close" {
		return false
	}
	return true
}

func handleEncoding(s string) string {
	encodings := strings.Split(s, ",")
	if len(encodings) == 0 {
		return ""
	}
	for _, encoding := range encodings {
		encoding = strings.ToLower(strings.TrimSpace(encoding))
		if slices.Contains(supportedEncodings, encoding) {
			return encoding
		}
	}
	return ""
}

func parseRequest(line string) (map[string]string, error) {
	if line == "" {
		return nil, fmt.Errorf("empty request line")
	}

	parts := strings.Split(line, " ")
	if len(parts) < 3 {
		return nil, fmt.Errorf("invalid request line: %s", line)
	}

	return map[string]string{
		"method":  parts[0],
		"path":    parts[1],
		"version": parts[2],
	}, nil
}

func handleGet(conn net.Conn, path string, headers map[string]string, encoding string) {
	if path == "/" {
		conn.Write([]byte("HTTP/1.1 200 OK\r\n\r\n"))
	} else if strings.HasPrefix(path, "/echo") {
		responseBody := []byte(strings.TrimPrefix(path, "/echo/"))
		if encoding != "" {
			if encoding == "gzip" {
				var err error
				responseBody, err = gzipCompress(responseBody)
				if err != nil {
					conn.Write([]byte("HTTP/1.1 500 Internal Server Error\r\n\r\n"))
					return
				}
			}
		}

		conn.Write([]byte("HTTP/1.1 200 OK\r\n"))
		if encoding != "" {
			conn.Write([]byte(fmt.Sprintf("%s: %s\r\n", ContentEncoding, encoding)))
		}
		conn.Write([]byte(fmt.Sprintf("%s: text/plain\r\n", ContentType)))
		conn.Write([]byte(fmt.Sprintf("%s: %d\r\n", ContentLength, len(responseBody))))
		conn.Write([]byte("\r\n"))
		conn.Write([]byte(responseBody))
	} else if strings.HasPrefix(path, "/user-agent") {
		userAgent := headers[string(UserAgent)]
		if userAgent == "" {
			userAgent = "Unknown"
		}

		conn.Write([]byte("HTTP/1.1 200 OK\r\n"))
		conn.Write([]byte(fmt.Sprintf("%s: text/plain\r\n", ContentType)))
		conn.Write([]byte(fmt.Sprintf("%s: %d\r\n", ContentLength, len(userAgent))))
		conn.Write([]byte("\r\n"))
		conn.Write([]byte(userAgent))
	} else if strings.HasPrefix(path, "/files") {
		file := strings.TrimPrefix(path, "/files/")
		if file == "" {
			conn.Write([]byte("HTTP/1.1 405 Method Not Allowed\r\n\r\n"))
			return
		}
		if directory == "" {
			conn.Write([]byte("HTTP/1.1 500 Internal Server Error\r\n\r\n"))
			return
		}

		data, err := os.ReadFile(fmt.Sprintf("%s/%s", directory, file))
		if err != nil {
			conn.Write([]byte("HTTP/1.1 404 Not Found\r\n\r\n"))
			return
		}

		conn.Write([]byte("HTTP/1.1 200 OK\r\n"))
		conn.Write([]byte(fmt.Sprintf("%s: application/octet-stream\r\n", ContentType)))
		conn.Write([]byte(fmt.Sprintf("%s: %d\r\n", ContentLength, len(data))))
		conn.Write([]byte("\r\n"))
		conn.Write([]byte(data))
	} else {
		conn.Write([]byte("HTTP/1.1 404 Not Found\r\n\r\n"))
	}
}

func gzipCompress(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)

	_, err := zw.Write(b)
	if err != nil {
		return []byte{}, err
	}

	if err := zw.Close(); err != nil {
		return []byte{}, err
	}

	return buf.Bytes(), nil
}

func parseHeaders(lines []string) map[string]string {
	headers := make(map[string]string)
	for _, line := range lines {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			key := strings.ToLower(strings.TrimSpace(parts[0]))
			value := strings.TrimSpace(parts[1])
			headers[key] = value
		}
	}
	return headers
}

func handlePost(conn net.Conn, path string, headers map[string]string, body []byte) {
	if strings.HasPrefix(path, "/files") {
		filename := strings.TrimPrefix(path, "/files/")
		if filename == "" {
			conn.Write([]byte("HTTP/1.1 405 Method Not Allowed\r\n\r\n"))
			return
		}
		if directory == "" {
			conn.Write([]byte("HTTP/1.1 500 Internal Server Error\r\n\r\n"))
			return
		}

		err := os.WriteFile(fmt.Sprintf("%s/%s", directory, filename), body, 0644)
		if err != nil {
			conn.Write([]byte("HTTP/1.1 500 Internal Server Error\r\n\r\n"))
			return
		}

		conn.Write([]byte("HTTP/1.1 201 Created\r\n\r\n"))
	}
}

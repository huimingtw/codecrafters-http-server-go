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

var errorConnectionClosed = errors.New("connection close requested") // client requested connection close with Connection: close header
var errorConnectionEOF = errors.New("connection closed by client")   // connection ends unexpectedly without a close request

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
	for handleRead(reader, conn) == nil {
	}
}

func handleRead(reader *bufio.Reader, conn net.Conn) error {
	lines := []string{}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				return errorConnectionEOF
			}
			conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			return err
		} else if line == "\r\n" {
			break
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return fmt.Errorf("empty request")
	}

	requestLine, headerLines := lines[0], lines[1:]
	request, err := parseRequest(requestLine)
	if err != nil {
		conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return err
	}

	method, path := request["method"], request["path"]
	headers := parseHeaders(headerLines)
	contentLength := headers[string(ContentLength)]
	var body []byte
	if contentLength != "" {
		length, err := strconv.Atoi(contentLength)
		if err != nil || length < 0 {
			conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			return err
		}
		body = make([]byte, length)
		_, err = io.ReadFull(reader, body)
		if err != nil {
			conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			return err
		}
	}

	encoding := ""
	if headers[string(AcceptEncoding)] != "" {
		encoding = handleEncoding(headers[string(AcceptEncoding)])
	}

	connectionClose := strings.ToLower(headers[string(Connection)]) == "close"

	switch method {
	case "GET":
		handleGet(conn, path, headers, encoding, connectionClose)
	case "POST":
		handlePost(conn, path, headers, body)
	default:
		conn.Write([]byte("HTTP/1.1 405 Method Not Allowed\r\n\r\n"))
	}

	// http 1.1 defaults to keep-alive unless Connection: close is specified
	if connectionClose {
		return errorConnectionClosed
	}
	return nil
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

func handleRoot(conn net.Conn, connectionClose bool) {
	header := "HTTP/1.1 200 OK\r\n"
	if connectionClose {
		header += "Connection: close\r\n"
	}
	header += "\r\n"

	conn.Write([]byte(header))
}

func handleEcho(conn net.Conn, path string, encoding string, connectionClose bool) {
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

	header := "HTTP/1.1 200 OK\r\n"
	if encoding != "" {
		header += fmt.Sprintf("%s: %s\r\n", ContentEncoding, encoding)
	}
	header += fmt.Sprintf("%s: text/plain\r\n", ContentType)
	header += fmt.Sprintf("%s: %d\r\n", ContentLength, len(responseBody))
	if connectionClose {
		header += "Connection: close\r\n"
	}
	header += "\r\n"

	conn.Write([]byte(header))
	conn.Write(responseBody)
}

func handleUserAgent(conn net.Conn, headers map[string]string, connectionClose bool) {
	userAgent := headers[string(UserAgent)]
	if userAgent == "" {
		userAgent = "Unknown"
	}

	header := "HTTP/1.1 200 OK\r\n"
	header += fmt.Sprintf("%s: text/plain\r\n", ContentType)
	header += fmt.Sprintf("%s: %d\r\n", ContentLength, len(userAgent))
	if connectionClose {
		header += "Connection: close\r\n"
	}
	header += "\r\n"

	conn.Write([]byte(header))
	conn.Write([]byte(userAgent))
}

func handleFiles(conn net.Conn, path string, connectionClose bool) {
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

	header := "HTTP/1.1 200 OK\r\n"
	header += fmt.Sprintf("%s: application/octet-stream\r\n", ContentType)
	header += fmt.Sprintf("%s: %d\r\n", ContentLength, len(data))
	if connectionClose {
		header += "Connection: close\r\n"
	}
	header += "\r\n"

	conn.Write([]byte(header))
	conn.Write(data)
}

func handleGet(conn net.Conn, path string, headers map[string]string, encoding string, connectionClose bool) {
	switch {
	case path == "/":
		handleRoot(conn, connectionClose)
	case strings.HasPrefix(path, "/echo"):
		handleEcho(conn, path, encoding, connectionClose)
	case strings.HasPrefix(path, "/user-agent"):
		handleUserAgent(conn, headers, connectionClose)
	case strings.HasPrefix(path, "/files"):
		handleFiles(conn, path, connectionClose)
	default:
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

package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
)

var directory string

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
	reader := bufio.NewReader(conn)
	lines := []string{}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			break
		} else if line == "\r\n" {
			break
		}
		lines = append(lines, line)
	}

	requestLine, headerLines := lines[0], lines[1:]
	request, err := parseRequest(requestLine)
	if err != nil {
		conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
	}

	method, path := request["method"], request["path"]
	headers := parseHeaders(headerLines)
	contentLength := headers["Content-Length"]
	var body []byte
	if contentLength != "" {
		length, err := strconv.Atoi(contentLength)
		if err != nil || length < 0 {
			conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			return
		}
		body = make([]byte, length)
		_, err = io.ReadFull(reader, body)
		if err != nil {
			conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		}

		// then?
	}

	switch method {
	case "GET":
		handleGet(conn, path, headers)
	case "POST":
		handlePost(conn, path, headers, body)
	default:
		conn.Write([]byte("HTTP/1.1 405 Method Not Allowed\r\n\r\n"))
	}
}

func parseRequest(line string) (map[string]string, error) {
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

func handleGet(conn net.Conn, path string, headers map[string]string) {
	if path == "/" {
		conn.Write([]byte("HTTP/1.1 200 OK\r\n\r\n"))
	} else if strings.HasPrefix(path, "/echo") {
		term := strings.TrimPrefix(path, "/echo/")

		conn.Write([]byte("HTTP/1.1 200 OK\r\n"))
		conn.Write([]byte("Content-Type: text/plain\r\n"))
		conn.Write(fmt.Appendf(nil, "Content-Length: %d\r\n", len(term)))
		conn.Write([]byte("\r\n"))
		conn.Write([]byte(term))
	} else if strings.HasPrefix(path, "/user-agent") {
		userAgent := headers["User-Agent"]
		if userAgent == "" {
			userAgent = "Unknown"
		}

		conn.Write([]byte("HTTP/1.1 200 OK\r\n"))
		conn.Write([]byte("Content-Type: text/plain\r\n"))
		conn.Write(fmt.Appendf(nil, "Content-Length: %d\r\n", len(userAgent)))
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
		conn.Write([]byte("Content-Type: application/octet-stream\r\n"))
		conn.Write(fmt.Appendf(nil, "Content-Length: %d\r\n", len(data)))
		conn.Write([]byte("\r\n"))
		conn.Write([]byte(data))
	} else {
		conn.Write([]byte("HTTP/1.1 404 Not Found\r\n\r\n"))
	}
}

func parseHeaders(lines []string) map[string]string {
	headers := make(map[string]string)
	for _, line := range lines {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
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

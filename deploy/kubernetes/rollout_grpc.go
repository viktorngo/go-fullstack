//go:build rollout_probe

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 3 {
		return errors.New("usage: grpc-probe <ingress-host[:port]> <before|during|after> <todo-id>")
	}
	target, err := ingressTarget(args[0])
	if err != nil {
		return err
	}
	phase, id := args[1], args[2]
	switch phase {
	case "before":
		if id != "" {
			return errors.New("the preflight probe creates its own Todo")
		}
	case "during", "after":
		if parsed, err := uuid.Parse(id); err != nil || parsed == uuid.Nil {
			return errors.New("the rollout probe requires a valid Todo ID")
		}
	default:
		return errors.New("invalid rollout probe phase")
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		MinVersion: tls.VersionTLS12,
	})))
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if token := os.Getenv("ROLLOUT_GRPC_BEARER_TOKEN"); token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	}
	id, err = syncProbe(ctx, v1.NewTodoServiceClient(conn), phase, id)
	if err != nil {
		return fmt.Errorf("SyncTodos via %s (%s rollout): %w", target, phase, err)
	}
	fmt.Println(id)
	return nil
}

func ingressTarget(hostPort string) (string, error) {
	u, err := url.Parse("https://" + hostPort)
	if err != nil || u.Host != hostPort || u.Hostname() == "" {
		return "", errors.New("gRPC Ingress must be a hostname or hostname:port")
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return "", errors.New("invalid gRPC Ingress port")
	}
	return net.JoinHostPort(u.Hostname(), port), nil
}

func syncProbe(ctx context.Context, client v1.TodoServiceClient, phase, id string) (string, error) {
	stream, err := client.SyncTodos(ctx)
	if err != nil {
		return "", fmt.Errorf("open stream: %w", err)
	}
	for i := 1; i <= 2; i++ {
		title := fmt.Sprintf("rollout probe %s %d", phase, i)
		req := &v1.SyncTodoRequest{Action: "update", Todo: &v1.Todo{Id: id, Title: title},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}}}
		wantAction := "updated"
		switch {
		case id == "":
			req = &v1.SyncTodoRequest{Action: "create", Todo: &v1.Todo{Title: title}}
			wantAction = "created"
		case phase == "after" && i == 2:
			req = &v1.SyncTodoRequest{Action: "delete", Id: id}
			wantAction = "deleted"
		}
		if err := stream.Send(req); err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("send %s: %w", req.Action, err)
		}
		event, err := stream.Recv()
		if err != nil {
			return "", fmt.Errorf("receive %s event: %w", wantAction, err)
		}
		todo := event.GetTodo()
		if id == "" {
			id = todo.GetId()
			if parsed, err := uuid.Parse(id); err != nil || parsed == uuid.Nil {
				return "", errors.New("created event had an invalid Todo ID")
			}
		}
		if event.GetAction() != wantAction || todo.GetId() != id ||
			(wantAction != "deleted" && todo.GetTitle() != title) {
			return "", fmt.Errorf("%s event did not match the requested Todo change", wantAction)
		}
	}
	if err := stream.CloseSend(); err != nil {
		return "", fmt.Errorf("close send side: %w", err)
	}
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		if err == nil {
			return "", errors.New("unexpected extra Todo event")
		}
		return "", fmt.Errorf("finish stream: %w", err)
	}
	return id, nil
}

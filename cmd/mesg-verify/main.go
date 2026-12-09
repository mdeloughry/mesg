// mesg-verify checks a channel's history: every author signature, every
// home-node signature, and that no message is missing or out of order.
//
//	go run ./cmd/mesg-verify -node node.pub history.jsonl
//	curl -s https://mesg.sh/... | go run ./cmd/mesg-verify -node node.pub -
//
// It only imports the protocol package, so it trusts nothing the node
// says except its public key. Exit status: 0 verified, 1 problems, 2 usage.
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"app/protocol"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("mesg-verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	nodeKey := flags.String("node", "", "home node's public key: a file holding an authorized_keys line, or the line itself")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: mesg-verify -node KEY HISTORY\n\nHISTORY is a JSON Lines file, an http(s) URL, or - for stdin.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *nodeKey == "" || flags.NArg() != 1 {
		flags.Usage()
		return 2
	}

	node, err := loadKey(*nodeKey)
	if err != nil {
		fmt.Fprintln(stderr, "mesg-verify:", err)
		return 2
	}
	history, err := open(flags.Arg(0), stdin)
	if err != nil {
		fmt.Fprintln(stderr, "mesg-verify:", err)
		return 2
	}
	defer history.Close()

	report := protocol.VerifyHistory(history, node)

	fmt.Fprintf(stdout, "node     %s\n", ssh.FingerprintSHA256(node))
	fmt.Fprintf(stdout, "channel  %s\n", report.Channel)
	fmt.Fprintf(stdout, "messages %d (seq %d to %d)\n", report.Messages, report.FirstSeq, report.LastSeq)
	uids := make([]int64, 0, len(report.Authors))
	for uid := range report.Authors {
		uids = append(uids, uid)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
	for _, uid := range uids {
		fmt.Fprintf(stdout, "uid %-8d %s\n", uid, strings.Join(report.Authors[uid], " "))
	}
	for _, p := range report.Problems {
		fmt.Fprintln(stdout, "FAIL", p)
	}

	switch {
	case report.Messages == 0:
		fmt.Fprintln(stdout, "FAIL no messages")
		return 1
	case !report.OK():
		fmt.Fprintf(stdout, "FAIL %d problems\n", len(report.Problems))
		return 1
	}
	fmt.Fprintln(stdout, "ok   every sig and nsig verified, no gaps")

	return 0
}

func loadKey(s string) (ssh.PublicKey, error) {
	line := []byte(s)
	if !strings.HasPrefix(s, "ssh-") && !strings.HasPrefix(s, "ecdsa-") {
		b, err := os.ReadFile(s)
		if err != nil {
			return nil, err
		}
		line = b
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey(line)
	if err != nil {
		return nil, fmt.Errorf("node key: %w", err)
	}

	return key, nil
}

func open(source string, stdin io.Reader) (io.ReadCloser, error) {
	switch {
	case source == "-":
		return io.NopCloser(stdin), nil
	case strings.HasPrefix(source, "https://") || strings.HasPrefix(source, "http://"):
		client := &http.Client{Timeout: time.Minute}
		res, err := client.Get(source)
		if err != nil {
			return nil, err
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			return nil, fmt.Errorf("%s: %s", source, res.Status)
		}
		return res.Body, nil
	default:
		return os.Open(source)
	}
}

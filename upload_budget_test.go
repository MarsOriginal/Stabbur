package main

import (
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPairingFileHasOneHostAcrossProcesses(t *testing.T) {
	const childFolder = "STABBUR_TEST_LOCK_FOLDER"
	if folder := os.Getenv(childFolder); folder != "" {
		second, err := newStore(folder, "local-test-secret")
		if second != nil {
			second.close()
		}
		if !errors.Is(err, errStoreInUse) {
			t.Fatalf("second host lock: %v", err)
		}
		return
	}
	folder := testFolder(t)
	first := openTestStore(t, folder)
	defer first.close()
	host := testCaller{store: first, admin: true}
	phone := (testCaller{store: first}).join(t, host.invite(t), "Fixture phone")
	child := exec.Command(os.Args[0], "-test.run=^TestPairingFileHasOneHostAcrossProcesses$")
	child.Env = append(os.Environ(), childFolder+"="+folder)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("child lock check: %v\n%s", err, output)
	}
	id := host.state(t).Devices[0].ID
	checkStatus(t, host.postJSON(t, "/api/revoke", map[string]string{"id": id}), 200)
	first.close()
	next := openTestStore(t, folder)
	defer next.close()
	phone.store = next
	if phone.state(t).Role != "guest" {
		t.Fatal("revoked device returned after restart")
	}
}

func TestUploadAdmissionReservesSpaceUntilBytesAreWritten(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	// Use synthetic counters and small real uploads, without filling a volume.
	free := spareDiskBytes + 12
	s.uploads.available = func() (uint64, error) { return free, nil }
	first, err := s.uploads.begin(9, false)
	if err != nil {
		t.Fatal(err)
	}
	checkStatus(t, host.upload("second.txt", strings.NewReader("four"), 4), 507)
	// Six bytes landed on disk. They must not count a second time in pending.
	writer := uploadFileWriter{file: io.Discard, reservation: first}
	if _, err := writer.Write([]byte("123456")); err != nil {
		t.Fatal(err)
	}
	free -= 6
	checkStatus(t, host.upload("fits.txt", strings.NewReader("123"), 3), 201)
	first.release()
	checkStatus(t, host.upload("now-fits.txt", strings.NewReader("1234"), 4), 201)
	free = spareDiskBytes - 1
	checkStatus(t, host.upload("low.txt", strings.NewReader("x"), 1), 507)
	s.uploads.available = func() (uint64, error) { return 0, errors.New("fixture unavailable") }
	checkStatus(t, host.upload("unknown.txt", strings.NewReader("x"), 1), 507)
	if seen := len(host.state(t).Files); seen != 2 {
		t.Fatalf("failed admission published files: %d", seen)
	}
	if s.uploads.active != 0 || s.uploads.pending != 0 {
		t.Fatal("unused reservation left behind")
	}
}

func TestBusyUploadAdmissionAndDisklessReplay(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	free := spareDiskBytes + 32
	s.uploads.available = func() (uint64, error) { return free, nil }
	upload := func() int {
		return host.do("POST", "/api/upload?name=file.txt", strings.NewReader("one"), map[string]string{
			"X-File-Size": "3", "X-Transfer-Id": "test-transfer-id-123",
		}).Code
	}
	if status := upload(); status != 201 {
		t.Fatalf("first upload: %d", status)
	}
	free = 0
	if status := upload(); status != 201 {
		t.Fatalf("existing receipt needs extra disk: %d", status)
	}
	held := make([]*uploadReservation, 0, maxUploads)
	for range maxUploads {
		r, err := s.uploads.begin(0, true)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, r)
	}
	if status := upload(); status != 429 {
		t.Fatalf("excess concurrent upload: %d", status)
	}
	for _, ticket := range held {
		ticket.release()
	}
	if status := upload(); status != 201 {
		t.Fatalf("slots did not recover: %d", status)
	}
}

type shortDiskWrite struct{}

func (shortDiskWrite) Write([]byte) (int, error) { return 1, errors.New("simulated storage failure") }

func TestShortDiskWriteAndShortRequestAreDistinguished(t *testing.T) {
	budget := uploadBudget{available: func() (uint64, error) { return spareDiskBytes + 20, nil }}
	reservation, err := budget.begin(3, false)
	if err != nil {
		t.Fatal(err)
	}
	n, err := copyUploadBody(shortDiskWrite{}, strings.NewReader("abc"), 3, reservation, nil)
	if n != 1 || !errors.Is(err, errUploadWrite) {
		t.Fatalf("short disk write: %d, %v", n, err)
	}
	reservation.release()
	reservation, err = budget.begin(3, false)
	if err != nil {
		t.Fatal(err)
	}
	n, err = copyUploadBody(io.Discard, strings.NewReader("a"), 3, reservation, nil)
	if n != 1 || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("short request: %d, %v", n, err)
	}
	reservation.release()
	if budget.pending != 0 || budget.active != 0 {
		t.Fatal("failed uploads retained budget")
	}
}

func TestStagedUploadIdentityRejectsAReplacedFile(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const name = ".stabbur-part-owned"
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	original, err := f.Stat()
	f.Close()
	if err != nil || !sameStagedFile(root, name, original) {
		t.Fatal("own staging file was not recognized")
	}
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("created outside the upload"), 0600); err != nil {
		t.Fatal(err)
	}
	if sameStagedFile(root, name, original) {
		t.Fatal("replacement treated as original staging file")
	}
}

type readDeadlineLog struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
}

func (w *readDeadlineLog) SetReadDeadline(next time.Time) error {
	w.deadlines = append(w.deadlines, next)
	return nil
}

func TestUploadReadDeadlineFollowsProgress(t *testing.T) {
	w := &readDeadlineLog{ResponseRecorder: httptest.NewRecorder()}
	r, err := uploadBodyWithDeadline(w, strings.NewReader("fixture bytes"))
	if err != nil || len(w.deadlines) != 1 {
		t.Fatalf("initial read deadline: %v %v", err, w.deadlines)
	}
	body := r.(*activeUploadBody)
	// A subsequent chunk arriving later in a long transfer advances the deadline.
	t0 := time.Now().Add(-3 * uploadIdleTimeout)
	w.deadlines = nil
	body.refreshAt = time.Time{}
	if err := body.renew(t0); err != nil {
		t.Fatal(err)
	}
	if err := body.renew(t0.Add(100 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if len(w.deadlines) != 1 {
		t.Fatal("unnecessarily rescheduled for every chunk")
	}
	if _, err := body.Read(make([]byte, 16)); err != nil {
		t.Fatal(err)
	}
	if len(w.deadlines) != 2 || !w.deadlines[1].After(w.deadlines[0].Add(uploadIdleTimeout)) {
		t.Fatal("active transfer had a total time limit")
	}
	if _, err := body.Read(make([]byte, 16)); err != io.EOF {
		t.Fatal(err)
	}
	if len(w.deadlines) != 2 {
		t.Fatal("no bytes arrived, but the deadline advanced")
	}
}

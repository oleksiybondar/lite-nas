package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"lite-nas/shared/fileaccess"
)

// mustStreamHEIC returns the absolute path of the synthetic decoder fixture.
func mustStreamHEIC(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata", "blue-64.HEIC"))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// Requirements: stream-service-svc/FR-005 and TR-001.
func TestFFmpegConvertsOriginalVideoToFragmentedMP4(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("host ffmpeg is not installed")
	}
	for _, media := range []struct{ extension, format string }{
		{"avi", "avi"},
		{"mov", "mov"},
		{"mpg", "mpeg"},
	} {
		t.Run(media.extension, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "source."+media.extension)
			command := exec.Command("/usr/bin/ffmpeg", "-nostdin", "-loglevel", "error", "-y",
				"-f", "lavfi", "-i", "testsrc=size=64x64:rate=1", "-t", "1",
				"-c:v", "mpeg4", "-f", media.format, path)
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("create source media: %v: %s", err, output)
			}
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			var output bytes.Buffer
			if err := convertFile(context.Background(), file, 0, &output); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), "ftyp") ||
				!strings.Contains(output.String(), "moof") || !strings.Contains(output.String(), "mdat") {
				t.Fatalf("transcode output has %d bytes without MP4 fragments", output.Len())
			}
		})
	}
}

// Requirements: stream-service-svc/FR-005 and TR-001.
func TestFFmpegCopiesOnlyCompatibleUnseekedVideo(t *testing.T) {
	for _, test := range []struct {
		name, pixelFormat string
		start             int64
		copied            bool
	}{
		{name: "compatible video", pixelFormat: "yuv420p", copied: true},
		{name: "incompatible pixel format", pixelFormat: "yuv444p"},
		{name: "seek inside a GOP", pixelFormat: "yuv420p", start: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := mustSyntheticH264(t, test.pixelFormat)
			var output bytes.Buffer
			if err := convertFile(t.Context(), source, test.start, &output); err != nil {
				t.Fatal(err)
			}
			original := mustVideoPacketHashes(t, source.Name(), nil)
			converted := mustVideoPacketHashes(t, "pipe:0", &output)
			if test.copied {
				if !bytes.Equal(original, converted) {
					t.Fatal("passthrough modified the compressed video packets")
				}
				return
			}
			for _, packet := range bytes.Fields(converted) {
				if bytes.Contains(original, packet) {
					t.Fatal("encoder path retained an original compressed video packet")
				}
			}
		})
	}
}

// Requirements: stream-service-svc/FR-005 and TR-001.
func TestFFmpegConvertsAudioDuringVideoPassthrough(t *testing.T) {
	source := mustSyntheticH264(t, "yuv420p")
	var output bytes.Buffer
	if err := convertFile(t.Context(), source, 0, &output); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("/usr/bin/ffprobe", "-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=codec_name", "-of", "csv=p=0", "-i", "pipe:0")
	command.Stdin = &output
	codec, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("read audio codec: %v: %s", err, codec)
	}
	if got := strings.TrimSpace(string(codec)); got != "aac" {
		t.Fatalf("audio codec = %q, want AAC", got)
	}
}

// mustSyntheticH264 creates a small H.264 source with non-AAC audio and a
// single keyframe so the one-second seek is not aligned to it.
func mustSyntheticH264(t *testing.T, pixelFormat string) *os.File {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("host %s is not installed", tool)
		}
	}
	path := filepath.Join(t.TempDir(), "source.mkv")
	command := exec.Command("/usr/bin/ffmpeg", "-nostdin", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=64x64:rate=4",
		"-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000",
		"-t", "3", "-c:v", "libx264", "-threads", "1", "-g", "30",
		"-keyint_min", "30", "-sc_threshold", "0", "-pix_fmt", pixelFormat, "-c:a", "pcm_s16le", path)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create H.264 source: %v: %s", err, output)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

// mustVideoPacketHashes reads compressed video packet hashes without decoding.
func mustVideoPacketHashes(t *testing.T, input string, stdin io.Reader) []byte {
	t.Helper()
	command := exec.Command("/usr/bin/ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_packets", "-show_entries", "packet=data_hash", "-show_data_hash", "sha256", "-of", "csv=p=0", "-i", input)
	command.Stdin = stdin
	output, err := command.CombinedOutput()
	if err != nil || len(output) == 0 {
		t.Fatalf("read video packet hashes: %v: %s", err, output)
	}
	return output
}

// Requirements: stream-service-svc/FR-005.
func TestFFmpegConvertsStillJPEGToFragmentedMP4(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("host ffmpeg is not installed")
	}
	path := filepath.Join(t.TempDir(), "still.jpg")
	command := exec.Command("/usr/bin/ffmpeg", "-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "color=c=blue:s=64x64", "-frames:v", "1", path)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create JPEG still: %v: %s", err, output)
	}
	jpeg, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := convertJPEGToVideo(context.Background(), jpeg, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "ftyp") ||
		!strings.Contains(output.String(), "moof") || !strings.Contains(output.String(), "mdat") {
		t.Fatalf("still video has %d bytes without MP4 fragments", output.Len())
	}
}

// TestUserPreviewConvertsApprovedHEIC covers the inode-bound decoder helper.
func TestUserPreviewConvertsApprovedHEIC(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the preview helper intentionally refuses root")
	}
	if _, err := exec.LookPath("heif-dec"); err != nil {
		t.Skip("host heif-dec is not installed")
	}
	path := mustStreamHEIC(t)
	device, inode := mustMediaOperands(t, path)
	data := mustCaptureMediaStdout(t, func() error {
		return runUserPreview([]string{path, device, inode})
	})
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) || !bytes.HasSuffix(data, []byte{0xff, 0xd9}) {
		t.Fatalf("preview did not return a complete JPEG (%d bytes)", len(data))
	}
}

// TestUserTranscoderConvertsApprovedHEIC covers the still-video helper path.
func TestUserTranscoderConvertsApprovedHEIC(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the transcoder helper intentionally refuses root")
	}
	if _, err := exec.LookPath("heif-dec"); err != nil {
		t.Skip("host heif-dec is not installed")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("host ffmpeg is not installed")
	}
	path := mustStreamHEIC(t)
	device, inode := mustMediaOperands(t, path)
	data := mustCaptureMediaStdout(t, func() error {
		return runUserTranscoder([]string{path, device, inode, "0"})
	})
	if !strings.Contains(string(data), "ftyp") || !strings.Contains(string(data), "moof") {
		t.Fatalf("still transcode did not return fragmented MP4 (%d bytes)", len(data))
	}
}

// TestConversionStartersRejectUntrustedInputs checks the subprocess boundary.
func TestConversionStartersRejectUntrustedInputs(t *testing.T) {
	path := mustStreamHEIC(t)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		start func(string) error
	}{
		{"preview path", func(path string) error {
			_, err := startUserPreview(t.Context(), fileaccess.Subject{}, path, info)
			return err
		}},
		{"transcode path", func(path string) error {
			_, err := startUserTranscoder(t.Context(), fileaccess.Subject{}, path, info, 0)
			return err
		}},
		{"reader path", func(path string) error {
			_, err := userReader(t.Context(), fileaccess.Subject{}, path, info, 0, 1)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := test.start("-option"); err == nil {
				t.Fatal("accepted option-shaped path")
			}
		})
		t.Run(test.name+" identity", func(t *testing.T) {
			if err := test.start(path); err == nil {
				t.Fatal("accepted an unverified Unix identity")
			}
		})
	}
}

// TestConversionStartersLaunchForVerifiedAccount checks the fixed subprocess boundary.
func TestConversionStartersLaunchForVerifiedAccount(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("Unix helper identities must be non-root")
	}
	account, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	path := mustStreamHEIC(t)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	subject := fileaccess.Subject{Username: account.Username, UID: account.Uid}
	for _, test := range []struct {
		name  string
		start func() (io.ReadCloser, error)
	}{
		{"preview", func() (io.ReadCloser, error) {
			return startUserPreview(t.Context(), subject, path, info)
		}},
		{"transcode", func() (io.ReadCloser, error) {
			return startUserTranscoder(t.Context(), subject, path, info, 0)
		}},
		{"reader", func() (io.ReadCloser, error) {
			return userReader(t.Context(), subject, path, info, 0, 1)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader, err := test.start()
			if err != nil {
				t.Fatal(err)
			}
			if err := reader.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

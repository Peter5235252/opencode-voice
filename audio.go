package main

import (
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/gen2brain/malgo"
)

const captureSampleRate uint32 = 16000

type Capture struct {
	ctx        *malgo.AllocatedContext
	device     *malgo.Device
	deviceID   *malgo.DeviceID
	chunks     chan []float32
	pending    []float32
	sampleRate uint32
	deviceName string
	closeOnce  sync.Once
}

func OpenCapture(deviceQuery *string) (*Capture, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("could not initialize audio: %w", err)
	}

	devices, err := ctx.Devices(malgo.Capture)
	if err != nil {
		closeAudioContext(ctx)
		return nil, fmt.Errorf("could not enumerate audio devices: %w", err)
	}

	deviceName := "default input"
	var deviceID *malgo.DeviceID

	if deviceQuery != nil {
		needle := strings.ToLower(*deviceQuery)
		matches := 0
		for i := range devices {
			if !strings.Contains(strings.ToLower(devices[i].Name()), needle) {
				continue
			}
			matches++
			if matches == 1 {
				id := devices[i].ID
				deviceID = &id
				deviceName = devices[i].Name()
			}
		}

		if matches == 0 {
			closeAudioContext(ctx)
			return nil, fmt.Errorf(
				"no input device matches %q; use --list-devices to see the available names",
				*deviceQuery)
		}
		if matches > 1 {
			logf("note: more than one input device matches %q; using %s", *deviceQuery, deviceName)
		}
	} else {
		for i := range devices {
			if devices[i].IsDefault != 0 {
				deviceName = devices[i].Name()
				break
			}
		}
	}

	config := malgo.DefaultDeviceConfig(malgo.Capture)
	config.Capture.Format = malgo.FormatF32
	config.Capture.Channels = 1
	config.SampleRate = captureSampleRate
	if deviceID != nil {
		config.Capture.DeviceID = unsafe.Pointer(deviceID)
	}

	capture := &Capture{
		ctx:        ctx,
		deviceID:   deviceID,
		chunks:     make(chan []float32, 64),
		sampleRate: config.SampleRate,
		deviceName: deviceName,
	}

	callbacks := malgo.DeviceCallbacks{
		Data: func(_, input []byte, frameCount uint32) {
			if len(input) < 4 || frameCount == 0 {
				return
			}

			count := int(frameCount)
			if count*4 > len(input) {
				count = len(input) / 4
			}

			source := unsafe.Slice((*float32)(unsafe.Pointer(&input[0])), count)
			samples := make([]float32, count)
			copy(samples, source)

			// Never block the audio thread: drop audio if the consumer is behind.
			select {
			case capture.chunks <- samples:
			default:
			}
		},
	}

	device, err := malgo.InitDevice(ctx.Context, config, callbacks)
	if err != nil {
		closeAudioContext(ctx)
		return nil, fmt.Errorf("could not open audio input: %w", err)
	}

	if err := device.Start(); err != nil {
		device.Uninit()
		closeAudioContext(ctx)
		return nil, fmt.Errorf("could not start audio input: %w", err)
	}

	capture.device = device
	return capture, nil
}

// Read fills out with up to len(out) samples and returns how many were written.
// It never blocks.
func (c *Capture) Read(out []float32) int {
	count := copy(out, c.pending)
	c.pending = c.pending[count:]
	if count == len(out) {
		return count
	}

	for count < len(out) {
		select {
		case chunk := <-c.chunks:
			written := copy(out[count:], chunk)
			if written < len(chunk) {
				c.pending = append([]float32(nil), chunk[written:]...)
			}
			count += written
			if written < len(chunk) {
				return count
			}
		default:
			return count
		}
	}

	return count
}

func (c *Capture) Drain(buffer []float32) {
	for c.Read(buffer) > 0 {
	}
}

func (c *Capture) SampleRate() uint32 {
	return c.sampleRate
}

func (c *Capture) DeviceName() string {
	return c.deviceName
}

func (c *Capture) Close() {
	c.closeOnce.Do(func() {
		if c.device != nil {
			c.device.Uninit()
			c.device = nil
		}
		if c.ctx != nil {
			closeAudioContext(c.ctx)
			c.ctx = nil
		}
	})
}

func ListDevices() error {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return fmt.Errorf("could not initialize audio: %w", err)
	}
	defer closeAudioContext(ctx)

	devices, err := ctx.Devices(malgo.Capture)
	if err != nil {
		return fmt.Errorf("could not enumerate audio devices: %w", err)
	}

	if len(devices) == 0 {
		fmt.Println("(no audio input devices found)")
		return nil
	}

	for i := range devices {
		fmt.Println(devices[i].Name())
	}

	return nil
}

func closeAudioContext(ctx *malgo.AllocatedContext) {
	if ctx == nil {
		return
	}
	_ = ctx.Uninit()
	ctx.Free()
}

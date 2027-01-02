package mp4

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"testing"

	"github.com/orcaman/writerseeker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProbe(t *testing.T) {
	f, err := os.Open("./testdata/sample.mp4")
	require.NoError(t, err)
	defer f.Close()

	info, err := Probe(f)
	require.NoError(t, err)

	assert.Equal(t, BrandISOM(), info.MajorBrand)
	assert.Equal(t, uint32(0x200), info.MinorVersion)
	require.Len(t, info.CompatibleBrands, 4)
	assert.Equal(t, BrandISOM(), info.CompatibleBrands[0])
	assert.Equal(t, BrandISO2(), info.CompatibleBrands[1])
	assert.Equal(t, BrandAVC1(), info.CompatibleBrands[2])
	assert.Equal(t, BrandMP41(), info.CompatibleBrands[3])
	assert.False(t, info.FastStart)
	assert.Equal(t, uint32(1000), info.Timescale)
	assert.Equal(t, uint64(1024), info.Duration)

	require.Len(t, info.Tracks, 2)

	assert.Equal(t, uint32(1), info.Tracks[0].TrackID)
	assert.Equal(t, uint32(10240), info.Tracks[0].Timescale)
	assert.Equal(t, uint64(10240), info.Tracks[0].Duration)
	assert.Equal(t, CodecAVC1, info.Tracks[0].Codec)
	assert.Equal(t, uint8(1), info.Tracks[0].AVC.ConfigurationVersion)
	assert.Equal(t, uint8(0x64), info.Tracks[0].AVC.Profile)
	assert.Equal(t, uint8(0), info.Tracks[0].AVC.ProfileCompatibility)
	assert.Equal(t, uint8(0xc), info.Tracks[0].AVC.Level)
	assert.Equal(t, uint16(0x04), info.Tracks[0].AVC.LengthSize)
	assert.Equal(t, uint16(320), info.Tracks[0].AVC.Width)
	assert.Equal(t, uint16(180), info.Tracks[0].AVC.Height)
	assert.False(t, info.Tracks[0].Encrypted)
	require.Len(t, info.Tracks[0].EditList, 1)
	assert.Equal(t, int64(2048), info.Tracks[0].EditList[0].MediaTime)
	assert.Equal(t, uint64(1000), info.Tracks[0].EditList[0].SegmentDuration)
	require.Len(t, info.Tracks[0].Samples, 10)
	assert.Equal(t, uint32(3679), info.Tracks[0].Samples[0].Size)
	assert.Equal(t, uint32(15), info.Tracks[0].Samples[9].Size)
	assert.Equal(t, uint32(1024), info.Tracks[0].Samples[0].TimeDelta)
	assert.Equal(t, uint32(1024), info.Tracks[0].Samples[9].TimeDelta)
	assert.Equal(t, int64(2048), info.Tracks[0].Samples[0].CompositionTimeOffset)
	assert.Equal(t, int64(1024), info.Tracks[0].Samples[9].CompositionTimeOffset)
	require.Len(t, info.Tracks[0].Chunks, 9)
	assert.Equal(t, uint64(48), info.Tracks[0].Chunks[0].DataOffset)
	assert.Equal(t, uint64(6038), info.Tracks[0].Chunks[8].DataOffset)
	assert.Equal(t, uint32(2), info.Tracks[0].Chunks[0].SamplesPerChunk)
	assert.Equal(t, uint32(1), info.Tracks[0].Chunks[8].SamplesPerChunk)

	assert.Equal(t, uint32(2), info.Tracks[1].TrackID)
	assert.Equal(t, uint32(44100), info.Tracks[1].Timescale)
	assert.Equal(t, uint64(45124), info.Tracks[1].Duration)
	assert.Equal(t, CodecMP4A, info.Tracks[1].Codec)
	assert.Equal(t, uint8(0x40), info.Tracks[1].MP4A.OTI)
	assert.Equal(t, uint8(2), info.Tracks[1].MP4A.AudOTI)
	assert.Equal(t, uint16(2), info.Tracks[1].MP4A.ChannelCount)
	assert.False(t, info.Tracks[1].Encrypted)

	require.Len(t, info.Segments, 0)

	idxs, err := FindIDRFrames(f, info.Tracks[0])
	require.NoError(t, err)
	require.Len(t, idxs, 1)
	assert.Equal(t, 0, idxs[0])
}

func TestProbeCompactSampleSizes(t *testing.T) {
	data, err := os.ReadFile("./testdata/sample.mp4")
	require.NoError(t, err)
	want, err := Probe(bytes.NewReader(data))
	require.NoError(t, err)

	// Replace the video track's 32-bit sizes with the same 16-bit values.
	// Fill the space saved with a free box to keep all offsets unchanged.
	i := bytes.Index(data, []byte("stsz"))
	require.GreaterOrEqual(t, i, 4)
	box := data[i-4:]
	samples := want.Tracks[0].Samples
	oldSize := int(binary.BigEndian.Uint32(box))
	require.Equal(t, 20+4*len(samples), oldSize)
	newSize := 20 + 2*len(samples)
	require.GreaterOrEqual(t, oldSize-newSize, 8)
	binary.BigEndian.PutUint32(box, uint32(newSize))
	copy(box[4:], "stz2")
	box[15] = 16
	for j, sample := range samples {
		require.LessOrEqual(t, sample.Size, uint32(65535))
		binary.BigEndian.PutUint16(box[20+2*j:], uint16(sample.Size))
	}
	binary.BigEndian.PutUint32(box[newSize:], uint32(oldSize-newSize))
	copy(box[newSize+4:], "free")

	r := bytes.NewReader(data)
	got, err := Probe(r)
	require.NoError(t, err)
	require.Equal(t, want, got)
	idxs, err := FindIDRFrames(r, got.Tracks[0])
	require.NoError(t, err)
	assert.Equal(t, []int{0}, idxs)
}

func TestProbeConstantSampleSize(t *testing.T) {
	// AC-3 at 96 kbit/s: the stsz box gives one sample size for all samples
	f, err := os.Open("./testdata/sample_ac3.mp4")
	require.NoError(t, err)
	defer f.Close()

	info, err := Probe(f)
	require.NoError(t, err)
	require.Len(t, info.Tracks, 1)
	require.Len(t, info.Tracks[0].Samples, 5)
	for _, sample := range info.Tracks[0].Samples {
		assert.Equal(t, uint32(384), sample.Size)
		assert.Equal(t, uint32(1536), sample.TimeDelta)
	}
	require.Len(t, info.Tracks[0].Chunks, 1)
	assert.Equal(t, uint64(48), info.Tracks[0].Chunks[0].DataOffset)
	assert.Equal(t, uint32(5), info.Tracks[0].Chunks[0].SamplesPerChunk)
}

func TestFindIDRFramesEncrypted(t *testing.T) {
	b, err := os.ReadFile("./testdata/sample.mp4")
	require.NoError(t, err)
	r := bytes.NewReader(bytes.ReplaceAll(b, []byte("avc1"), []byte("encv")))

	info, err := Probe(r)
	require.NoError(t, err)
	require.True(t, info.Tracks[0].Encrypted)
	require.NotNil(t, info.Tracks[0].AVC)

	idxs, err := FindIDRFrames(r, info.Tracks[0])
	require.NoError(t, err)
	assert.Empty(t, idxs)
}

func TestProbeEncryptedVideo(t *testing.T) {
	f, err := os.Open("./testdata/sample_init.encv.mp4")
	require.NoError(t, err)
	defer f.Close()

	info, err := Probe(f)
	require.NoError(t, err)

	require.Len(t, info.Tracks, 2)

	assert.Equal(t, uint32(1), info.Tracks[0].TrackID)
	assert.Equal(t, CodecAVC1, info.Tracks[0].Codec)
	assert.True(t, info.Tracks[0].Encrypted)
	require.NotNil(t, info.Tracks[0].AVC)
	assert.Equal(t, uint8(0x1), info.Tracks[0].AVC.ConfigurationVersion)
	assert.Equal(t, uint8(0x4d), info.Tracks[0].AVC.Profile)
	assert.Equal(t, uint8(0x40), info.Tracks[0].AVC.ProfileCompatibility)
	assert.Equal(t, uint8(0x1f), info.Tracks[0].AVC.Level)
	assert.Equal(t, uint16(0x04), info.Tracks[0].AVC.LengthSize)
	assert.Equal(t, uint16(1280), info.Tracks[0].AVC.Width)
	assert.Equal(t, uint16(720), info.Tracks[0].AVC.Height)

	assert.Equal(t, uint32(2), info.Tracks[1].TrackID)
	assert.Equal(t, CodecMP4A, info.Tracks[1].Codec)
	assert.False(t, info.Tracks[1].Encrypted)
}

func TestProbeEncryptedAudio(t *testing.T) {
	f, err := os.Open("./testdata/sample_init.enca.mp4")
	require.NoError(t, err)
	defer f.Close()

	info, err := Probe(f)
	require.NoError(t, err)

	assert.Equal(t, uint32(1), info.Tracks[0].TrackID)
	assert.Equal(t, CodecAVC1, info.Tracks[0].Codec)
	assert.False(t, info.Tracks[0].Encrypted)

	assert.Equal(t, uint32(2), info.Tracks[1].TrackID)
	assert.Equal(t, CodecMP4A, info.Tracks[1].Codec)
	assert.True(t, info.Tracks[1].Encrypted)
}

func TestProbeWithFMP4(t *testing.T) {
	f, err := os.Open("./testdata/sample_fragmented.mp4")
	require.NoError(t, err)
	defer f.Close()

	info, err := Probe(f)
	require.NoError(t, err)

	require.Equal(t, 2, len(info.Tracks))
	require.Equal(t, 8, len(info.Segments))

	assert.Equal(t, uint32(1), info.Tracks[0].TrackID)
	assert.Equal(t, uint32(90000), info.Tracks[0].Timescale)

	assert.Equal(t, uint32(2), info.Tracks[1].TrackID)
	assert.Equal(t, uint32(44100), info.Tracks[1].Timescale)

	assert.Equal(t, uint32(1), info.Segments[0].TrackID)
	assert.Equal(t, uint64(1227), info.Segments[0].MoofOffset)
	assert.Equal(t, uint64(0), info.Segments[0].BaseMediaDecodeTime)
	assert.Equal(t, uint32(9000), info.Segments[0].DefaultSampleDuration)
	assert.Equal(t, uint32(3), info.Segments[0].SampleCount)
	assert.Equal(t, uint64(27000), info.Segments[0].Duration)
	assert.Equal(t, int64(18000), info.Segments[0].CompositionTimeOffset)
	assert.Equal(t, uint64(1054), info.Segments[0].Size)

	assert.Equal(t, uint32(2), info.Segments[1].TrackID)
	assert.Equal(t, uint64(2417), info.Segments[1].MoofOffset)
	assert.Equal(t, uint64(0), info.Segments[1].BaseMediaDecodeTime)
	assert.Equal(t, uint32(8830), info.Segments[1].DefaultSampleDuration)
	assert.Equal(t, uint32(5), info.Segments[1].SampleCount)
	assert.Equal(t, uint64(13407), info.Segments[1].Duration)
	assert.Equal(t, int64(0), info.Segments[1].CompositionTimeOffset)
	assert.Equal(t, uint64(177), info.Segments[1].Size)

	assert.Equal(t, uint32(1), info.Segments[2].TrackID)
	assert.Equal(t, uint64(2742), info.Segments[2].MoofOffset)
	assert.Equal(t, uint64(27000), info.Segments[2].BaseMediaDecodeTime)
	assert.Equal(t, uint32(9000), info.Segments[2].DefaultSampleDuration)
	assert.Equal(t, uint32(2), info.Segments[2].SampleCount)
	assert.Equal(t, uint64(18000), info.Segments[2].Duration)
	assert.Equal(t, int64(18000), info.Segments[2].CompositionTimeOffset)
	assert.Equal(t, uint64(282), info.Segments[2].Size)

	assert.Equal(t, uint32(2), info.Segments[3].TrackID)
	assert.Equal(t, uint64(3152), info.Segments[3].MoofOffset)
	assert.Equal(t, uint64(13407), info.Segments[3].BaseMediaDecodeTime)
	assert.Equal(t, uint32(1024), info.Segments[3].DefaultSampleDuration)
	assert.Equal(t, uint32(9), info.Segments[3].SampleCount)
	assert.Equal(t, uint64(9216), info.Segments[3].Duration)
	assert.Equal(t, int64(0), info.Segments[3].CompositionTimeOffset)
	assert.Equal(t, uint64(271), info.Segments[3].Size)
}

func TestProbeWithFMP4SeveralTrafs(t *testing.T) {
	// two moof boxes, each with a traf for the video track and one for the audio track
	f, err := os.Open("./testdata/sample_fragmented_muxed.mp4")
	require.NoError(t, err)
	defer f.Close()

	info, err := Probe(f)
	require.NoError(t, err)

	require.Len(t, info.Segments, 4)
	expected := []struct {
		trackID             uint32
		moofOffset          uint64
		baseMediaDecodeTime uint64
		sampleCount         uint32
		duration            uint64
		size                uint64
	}{
		{1, 1220, 0, 3, 4383, 1466},
		{2, 1220, 0, 4, 4096, 1150},
		{1, 4064, 4383, 3, 3072, 813},
		{2, 4064, 4096, 2, 1728, 552},
	}
	for i, e := range expected {
		assert.Equal(t, e.trackID, info.Segments[i].TrackID)
		assert.Equal(t, e.moofOffset, info.Segments[i].MoofOffset)
		assert.Equal(t, e.baseMediaDecodeTime, info.Segments[i].BaseMediaDecodeTime)
		assert.Equal(t, e.sampleCount, info.Segments[i].SampleCount)
		assert.Equal(t, e.duration, info.Segments[i].Duration)
		assert.Equal(t, e.size, info.Segments[i].Size)
	}
}

func TestProbeWithFMP4SeveralTruns(t *testing.T) {
	tfhd := &Tfhd{
		FullBox:               FullBox{Flags: [3]byte{0x00, 0x00, TfhdDefaultSampleDurationPresent | TfhdDefaultSampleSizePresent}},
		TrackID:               1,
		DefaultSampleDuration: 500,
		DefaultSampleSize:     7,
	}
	// duration, size and composition time offset
	full := &Trun{
		FullBox:     FullBox{Flags: [3]byte{0x00, 0x0b, 0x00}},
		SampleCount: 2,
		Entries: []TrunEntry{
			{SampleDuration: 1000, SampleSize: 10, SampleCompositionTimeOffsetV0: 3000},
			{SampleDuration: 1000, SampleSize: 20, SampleCompositionTimeOffsetV0: 3000},
		},
	}
	// data offset and first sample flags only, the rest comes from tfhd
	defaults := &Trun{
		FullBox:          FullBox{Flags: [3]byte{0x00, 0x00, 0x05}},
		SampleCount:      3,
		FirstSampleFlags: 0x02000000,
		Entries:          make([]TrunEntry, 3),
	}
	// size and negative composition time offset
	negative := &Trun{
		FullBox:     FullBox{Version: 1, Flags: [3]byte{0x00, 0x0a, 0x00}},
		SampleCount: 2,
		Entries: []TrunEntry{
			{SampleSize: 100, SampleCompositionTimeOffsetV1: -1800},
			{SampleSize: 200, SampleCompositionTimeOffsetV1: 0},
		},
	}
	empty := &Trun{}

	testCases := []struct {
		name                  string
		truns                 []*Trun
		sampleCount           uint32
		duration              uint64
		compositionTimeOffset int64
		size                  uint64
	}{
		{"no trun", nil, 0, 0, 0, 0},
		{"one trun", []*Trun{full}, 2, 2000, 3000, 30},
		{"one trun with defaults", []*Trun{defaults}, 3, 1500, 0, 21},
		{"two truns", []*Trun{full, defaults}, 5, 3500, 2000, 51},
		{"three truns", []*Trun{full, defaults, negative}, 7, 4500, 1700, 351},
		{"empty truns", []*Trun{empty, full, empty}, 2, 2000, 3000, 30},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			info, err := Probe(buildFragment(t, nil, tfhd, tc.truns))
			require.NoError(t, err)
			require.Len(t, info.Segments, 1)
			assert.Equal(t, tc.sampleCount, info.Segments[0].SampleCount)
			assert.Equal(t, tc.duration, info.Segments[0].Duration)
			assert.Equal(t, tc.compositionTimeOffset, info.Segments[0].CompositionTimeOffset)
			assert.Equal(t, tc.size, info.Segments[0].Size)
		})
	}
}

func TestProbeWithFMP4TrexDefaults(t *testing.T) {
	trex := &Trex{
		TrackID:               1,
		DefaultSampleDuration: 1000,
		DefaultSampleSize:     10,
	}
	// neither duration nor size per sample
	trun := &Trun{
		SampleCount: 3,
		Entries:     make([]TrunEntry, 3),
	}

	testCases := []struct {
		name                  string
		trexs                 []*Trex
		tfhd                  *Tfhd
		defaultSampleDuration uint32
		duration              uint64
		size                  uint64
	}{
		{
			name:                  "trex defaults",
			trexs:                 []*Trex{trex},
			tfhd:                  &Tfhd{TrackID: 1},
			defaultSampleDuration: 1000,
			duration:              3000,
			size:                  30,
		},
		{
			name:  "trex of another track",
			trexs: []*Trex{{TrackID: 2, DefaultSampleDuration: 1000, DefaultSampleSize: 10}},
			tfhd:  &Tfhd{TrackID: 1},
		},
		{
			name:  "tfhd overrides duration",
			trexs: []*Trex{trex},
			tfhd: &Tfhd{
				FullBox:               FullBox{Flags: [3]byte{0x00, 0x00, TfhdDefaultSampleDurationPresent}},
				TrackID:               1,
				DefaultSampleDuration: 500,
			},
			defaultSampleDuration: 500,
			duration:              1500,
			size:                  30,
		},
		{
			name:  "tfhd overrides size",
			trexs: []*Trex{trex},
			tfhd: &Tfhd{
				FullBox:           FullBox{Flags: [3]byte{0x00, 0x00, TfhdDefaultSampleSizePresent}},
				TrackID:           1,
				DefaultSampleSize: 7,
			},
			defaultSampleDuration: 1000,
			duration:              3000,
			size:                  21,
		},
		{
			name: "no trex",
			tfhd: &Tfhd{TrackID: 1},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			info, err := Probe(buildFragment(t, tc.trexs, tc.tfhd, []*Trun{trun}))
			require.NoError(t, err)
			require.Len(t, info.Segments, 1)
			assert.Equal(t, tc.defaultSampleDuration, info.Segments[0].DefaultSampleDuration)
			assert.Equal(t, uint32(3), info.Segments[0].SampleCount)
			assert.Equal(t, tc.duration, info.Segments[0].Duration)
			assert.Equal(t, tc.size, info.Segments[0].Size)
		})
	}
}

func TestProbeWithFMP4LargeSegment(t *testing.T) {
	tfhd := &Tfhd{
		FullBox:               FullBox{Flags: [3]byte{0x00, 0x00, TfhdDefaultSampleDurationPresent | TfhdDefaultSampleSizePresent}},
		TrackID:               1,
		DefaultSampleDuration: 0x80000000,
		DefaultSampleSize:     0x80000000,
	}
	// duration, size and composition time offset
	trun := &Trun{
		FullBox:     FullBox{Flags: [3]byte{0x00, 0x0b, 0x00}},
		SampleCount: 2,
		Entries: []TrunEntry{
			{SampleDuration: 0xffffffff, SampleSize: 0xffffffff, SampleCompositionTimeOffsetV0: 0x80000000},
			{SampleDuration: 0xffffffff, SampleSize: 0xffffffff, SampleCompositionTimeOffsetV0: 0x80000000},
		},
	}
	// durations and sizes from tfhd
	defaults := &Trun{
		SampleCount: 3,
		Entries:     make([]TrunEntry, 3),
	}

	info, err := Probe(buildFragment(t, nil, tfhd, []*Trun{trun, defaults}))
	require.NoError(t, err)
	require.Len(t, info.Segments, 1)
	assert.Equal(t, uint32(5), info.Segments[0].SampleCount)
	assert.Equal(t, uint64(0x1fffffffe+3*0x80000000), info.Segments[0].Duration)
	assert.Equal(t, int64(0x80000000), info.Segments[0].CompositionTimeOffset)
	assert.Equal(t, uint64(0x1fffffffe+3*0x80000000), info.Segments[0].Size)
}

// buildFragment writes a moov box with the trex boxes, if any, and a moof box
// with a single traf box.
func buildFragment(t *testing.T, trexs []*Trex, tfhd *Tfhd, truns []*Trun) io.ReadSeeker {
	ws := &writerseeker.WriterSeeker{}
	w := NewWriter(ws)
	startBox := func(boxType BoxType) {
		_, err := w.StartBox(&BoxInfo{Type: boxType})
		require.NoError(t, err)
	}
	endBox := func() {
		_, err := w.EndBox()
		require.NoError(t, err)
	}
	writeBox := func(box IImmutableBox) {
		startBox(box.GetType())
		_, err := Marshal(w, box, Context{})
		require.NoError(t, err)
		endBox()
	}
	if len(trexs) != 0 {
		startBox(BoxTypeMoov())
		startBox(BoxTypeMvex())
		for _, trex := range trexs {
			writeBox(trex)
		}
		endBox()
		endBox()
	}
	startBox(BoxTypeMoof())
	startBox(BoxTypeTraf())
	writeBox(tfhd)
	for _, trun := range truns {
		writeBox(trun)
	}
	endBox()
	endBox()
	return ws.BytesReader()
}

func TestProbeFra(t *testing.T) {
	f, err := os.Open("./testdata/sample_fragmented.mp4")
	require.NoError(t, err)
	defer f.Close()

	info, err := ProbeFra(f)
	require.NoError(t, err)

	require.Equal(t, 2, len(info.Tracks))
	require.Equal(t, 8, len(info.Segments))

	assert.Equal(t, uint32(1), info.Tracks[0].TrackID)
	assert.Equal(t, uint32(90000), info.Tracks[0].Timescale)

	assert.Equal(t, uint32(2), info.Tracks[1].TrackID)
	assert.Equal(t, uint32(44100), info.Tracks[1].Timescale)

	assert.Equal(t, uint32(1), info.Segments[0].TrackID)
	assert.Equal(t, uint64(1227), info.Segments[0].MoofOffset)
	assert.Equal(t, uint64(0), info.Segments[0].BaseMediaDecodeTime)
	assert.Equal(t, uint32(9000), info.Segments[0].DefaultSampleDuration)
	assert.Equal(t, uint32(3), info.Segments[0].SampleCount)
	assert.Equal(t, uint64(27000), info.Segments[0].Duration)
	assert.Equal(t, int64(18000), info.Segments[0].CompositionTimeOffset)

	assert.Equal(t, uint32(2), info.Segments[1].TrackID)
	assert.Equal(t, uint64(2417), info.Segments[1].MoofOffset)
	assert.Equal(t, uint64(0), info.Segments[1].BaseMediaDecodeTime)
	assert.Equal(t, uint32(8830), info.Segments[1].DefaultSampleDuration)
	assert.Equal(t, uint32(5), info.Segments[1].SampleCount)
	assert.Equal(t, uint64(13407), info.Segments[1].Duration)
	assert.Equal(t, int64(0), info.Segments[1].CompositionTimeOffset)

	assert.Equal(t, uint32(1), info.Segments[2].TrackID)
	assert.Equal(t, uint64(2742), info.Segments[2].MoofOffset)
	assert.Equal(t, uint64(27000), info.Segments[2].BaseMediaDecodeTime)
	assert.Equal(t, uint32(9000), info.Segments[2].DefaultSampleDuration)
	assert.Equal(t, uint32(2), info.Segments[2].SampleCount)
	assert.Equal(t, uint64(18000), info.Segments[2].Duration)
	assert.Equal(t, int64(18000), info.Segments[2].CompositionTimeOffset)

	assert.Equal(t, uint32(2), info.Segments[3].TrackID)
	assert.Equal(t, uint64(3152), info.Segments[3].MoofOffset)
	assert.Equal(t, uint64(13407), info.Segments[3].BaseMediaDecodeTime)
	assert.Equal(t, uint32(1024), info.Segments[3].DefaultSampleDuration)
	assert.Equal(t, uint32(9), info.Segments[3].SampleCount)
	assert.Equal(t, uint64(9216), info.Segments[3].Duration)
	assert.Equal(t, int64(0), info.Segments[3].CompositionTimeOffset)
}

func TestDetectAACProfile(t *testing.T) {
	testCases := []struct {
		name           string
		esds           *Esds
		expectedOTI    uint8
		expectedAudOTI uint8
	}{
		{
			name: "40.2",
			esds: &Esds{
				Descriptors: []Descriptor{
					{Tag: DecoderConfigDescrTag, DecoderConfigDescriptor: &DecoderConfigDescriptor{ObjectTypeIndication: 0x40}},
					{Tag: DecSpecificInfoTag, Data: []byte{
						// audio-object-type=0x2 (5bits), sample-frequency-index (4bits), padding (7bits)
						0x10, 0x00,
					}},
				},
			},
			expectedOTI:    0x40,
			expectedAudOTI: 2,
		},
		{
			name: "40.5 ExtAudType=5 SBR=1 SFI=0x0",
			esds: &Esds{
				Descriptors: []Descriptor{
					{Tag: DecoderConfigDescrTag, DecoderConfigDescriptor: &DecoderConfigDescriptor{ObjectTypeIndication: 0x40}},
					{Tag: DecSpecificInfoTag, Data: []byte{
						// audio-object-type=0x2 (5bits), sample-frequency-index (4bits),
						// channel config (4bits), GASpecificConfig (3bits),
						0x10, 0x00,
						// sync-extension-type=0x2b7 (11bits), audio-object-type=0x5 (5bits),
						0x56, 0xe5,
						// sbr=1 (1bit), sfi=0x0 (4bits), padding (3bits)
						0x80,
					}},
				},
			},
			expectedOTI:    0x40,
			expectedAudOTI: 5,
		},
		{
			name: "40.29 ExtAudType=5 SBR=1 SFI=0xf PS=1",
			esds: &Esds{
				Descriptors: []Descriptor{
					{Tag: DecoderConfigDescrTag, DecoderConfigDescriptor: &DecoderConfigDescriptor{ObjectTypeIndication: 0x40}},
					{Tag: DecSpecificInfoTag, Data: []byte{
						// audio-object-type=0x2 (5bits), sample-frequency-index (4bits),
						// channel config (4bits), GASpecificConfig (3bits),
						0x10, 0x00,
						// sync-extension-type=0x2b7 (11bits), audio-object-type=0x5 (5bits),
						0x56, 0xe5,
						// sbr=1 (1bit), sfi=0xf (4bits), ext (24bits),
						// sync-extension-type=0x548 (11bits), ps=1 (1bit), padding (7bits)
						0xf8, 0x00, 0x00, 0x05, 0x48, 0x80,
					}},
				},
			},
			expectedOTI:    0x40,
			expectedAudOTI: 29,
		},
		{
			name: "40.5 ExtAudType=5 SBR=1 SFI=0xf PS=0",
			esds: &Esds{
				Descriptors: []Descriptor{
					{Tag: DecoderConfigDescrTag, DecoderConfigDescriptor: &DecoderConfigDescriptor{ObjectTypeIndication: 0x40}},
					{Tag: DecSpecificInfoTag, Data: []byte{
						// audio-object-type=0x2 (5bits), sample-frequency-index (4bits),
						// channel config (4bits), GASpecificConfig (3bits),
						0x10, 0x00,
						// sync-extension-type=0x2b7 (11bits), audio-object-type=0x5 (5bits),
						0x56, 0xe5,
						// sbr=1 (1bit), sfi=0xf (4bits), ext (24bits),
						// sync-extension-type=0x548 (11bits), ps=0 (1bit), padding (7bits)
						0xf8, 0x00, 0x00, 0x05, 0x48, 0x00,
					}},
				},
			},
			expectedOTI:    0x40,
			expectedAudOTI: 5,
		},
		{
			name: "40.5 written by afconvert -d aach",
			esds: &Esds{
				Descriptors: []Descriptor{
					{Tag: DecoderConfigDescrTag, DecoderConfigDescriptor: &DecoderConfigDescriptor{ObjectTypeIndication: 0x40}},
					{Tag: DecSpecificInfoTag, Data: []byte{0x13, 0x90, 0x56, 0xe5, 0xa0}},
				},
			},
			expectedOTI:    0x40,
			expectedAudOTI: 5,
		},
		{
			name: "40.29 written by afconvert -d aacp",
			esds: &Esds{
				Descriptors: []Descriptor{
					{Tag: DecoderConfigDescrTag, DecoderConfigDescriptor: &DecoderConfigDescriptor{ObjectTypeIndication: 0x40}},
					{Tag: DecSpecificInfoTag, Data: []byte{0x13, 0x88, 0x56, 0xe5, 0xa5, 0x48, 0x80}},
				},
			},
			expectedOTI:    0x40,
			expectedAudOTI: 29,
		},
		{
			name: "40.2 sample-frequency-index=0xf",
			esds: &Esds{
				Descriptors: []Descriptor{
					{Tag: DecoderConfigDescrTag, DecoderConfigDescriptor: &DecoderConfigDescriptor{ObjectTypeIndication: 0x40}},
					{Tag: DecSpecificInfoTag, Data: []byte{
						// audio-object-type=0x2 (5bits), sample-frequency-index=0xf (4bits), ext(24bits), padding(7bits)
						0x17, 0x80, 0x00, 0x00, 0x00,
					}},
				},
			},
			expectedOTI:    0x40,
			expectedAudOTI: 2,
		},
		{
			name: "40.42",
			esds: &Esds{
				Descriptors: []Descriptor{
					{Tag: DecoderConfigDescrTag, DecoderConfigDescriptor: &DecoderConfigDescriptor{ObjectTypeIndication: 0x40}},
					{Tag: DecSpecificInfoTag, Data: []byte{
						// audio-object-type=0x1f (5bits), 0xa (6bits)
						// sample-frequency-index (4bits), padding (1bits)
						0xf9, 0x40,
					}},
				},
			},
			expectedOTI:    0x40,
			expectedAudOTI: 42,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			oti, audOTI, err := detectAACProfile(tc.esds)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedOTI, oti)
			assert.Equal(t, tc.expectedAudOTI, audOTI)
		})
	}
}

func TestBitrateLargeTimescale(t *testing.T) {
	// Ten minutes at 40 Mbit/s with timestamps in nanoseconds. The byte
	// count fits in uint32, but multiplying by 8 and the timescale overflows uint64.
	const timescale = 1000000000
	var samples Samples
	for i := 0; i < 600; i++ {
		samples = append(samples, &Sample{Size: 5000000, TimeDelta: timescale})
	}
	segments := Segments{{TrackID: 1, Size: 3000000000, Duration: 600 * timescale}}
	const want = uint64(40000000)
	assert.Equal(t, want, samples.GetBitrate(timescale))
	assert.Equal(t, want, samples.GetMaxBitrate(timescale, 600*timescale))
	assert.Equal(t, want, segments.GetBitrate(1, timescale))
	assert.Equal(t, want, segments.GetMaxBitrate(1, timescale))
}

func TestBitrateOutOfRange(t *testing.T) {
	segments := Segments{{TrackID: 1, Size: 3000000000, Duration: 1}}
	assert.Equal(t, ^uint64(0), segments.GetBitrate(1, 1000000000))
}

func TestSamplesGetBitrate(t *testing.T) {
	assert.Equal(t, uint64(0), Samples{}.GetBitrate(100))

	assert.Equal(t, uint64(14400), // = 900 / (50 / 100) * 8
		Samples{
			{TimeDelta: 10, Size: 100},
			{TimeDelta: 10, Size: 200},
			{TimeDelta: 10, Size: 300},
			{TimeDelta: 10, Size: 100},
			{TimeDelta: 10, Size: 200},
		}.GetBitrate(100))
}

func TestSamplesGetMaxBitrate(t *testing.T) {
	assert.Equal(t, uint64(0), Samples{}.GetMaxBitrate(100, 20))

	assert.Equal(t, uint64(20000), // = 500 / (20 / 100) * 8
		Samples{
			{TimeDelta: 10, Size: 100},
			{TimeDelta: 10, Size: 200},
			{TimeDelta: 10, Size: 300},
			{TimeDelta: 10, Size: 100},
			{TimeDelta: 10, Size: 200},
		}.GetMaxBitrate(100, 20))

	// samples whose time deltas are all zero must not divide by zero
	assert.Equal(t, uint64(0),
		Samples{
			{TimeDelta: 0, Size: 100},
			{TimeDelta: 0, Size: 200},
		}.GetMaxBitrate(100, 20))
}

func TestSegmentsGetBitrate(t *testing.T) {
	assert.Equal(t, uint64(0), Segments{}.GetBitrate(2, 100))

	assert.Equal(t, uint64(14400), // = 900 / (50 / 100) * 8
		Segments{
			{TrackID: 1, Duration: 10, Size: 300},
			{TrackID: 2, Duration: 10, Size: 100},
			{TrackID: 2, Duration: 10, Size: 200},
			{TrackID: 1, Duration: 10, Size: 200},
			{TrackID: 2, Duration: 10, Size: 300},
			{TrackID: 3, Duration: 10, Size: 700},
			{TrackID: 2, Duration: 10, Size: 100},
			{TrackID: 1, Duration: 10, Size: 800},
			{TrackID: 2, Duration: 10, Size: 200},
		}.GetBitrate(2, 100))
}

func TestSegmentsGetMaxBitrate(t *testing.T) {
	assert.Equal(t, uint64(0), Segments{}.GetMaxBitrate(2, 100))

	assert.Equal(t, uint64(24000), // = 300 / (10 / 100) * 8
		Segments{
			{TrackID: 1, Duration: 10, Size: 300},
			{TrackID: 2, Duration: 10, Size: 100},
			{TrackID: 2, Duration: 10, Size: 200},
			{TrackID: 1, Duration: 10, Size: 200},
			{TrackID: 2, Duration: 10, Size: 300},
			{TrackID: 3, Duration: 10, Size: 700},
			{TrackID: 2, Duration: 10, Size: 100},
			{TrackID: 1, Duration: 10, Size: 800},
			{TrackID: 2, Duration: 10, Size: 200},
		}.GetMaxBitrate(2, 100))
}

package mp4

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractBoxWithPayload(t *testing.T) {
	testCases := []struct {
		name     string
		path     BoxPath
		want     []*BoxInfoWithPayload
		hasError bool
	}{
		{
			name:     "empty box path",
			path:     BoxPath{},
			hasError: true,
		},
		{
			name: "invalid box path",
			path: BoxPath{BoxTypeUdta()},
			want: []*BoxInfoWithPayload{},
		},
		{
			name: "top level",
			path: BoxPath{BoxTypeMoov()},
			want: []*BoxInfoWithPayload{
				{
					Info:    BoxInfo{Offset: 6442, Size: 1836, HeaderSize: 8, Type: BoxTypeMoov()},
					Payload: &Moov{},
				},
			},
		},
		{
			name: "multi hit",
			path: BoxPath{BoxTypeMoov(), BoxTypeTrak(), BoxTypeMdia(), BoxTypeHdlr()},
			want: []*BoxInfoWithPayload{
				{
					Info: BoxInfo{Offset: 6734, Size: 44, HeaderSize: 8, Type: BoxTypeHdlr()},
					Payload: &Hdlr{
						HandlerType: [4]byte{'v', 'i', 'd', 'e'},
						Name:        "VideoHandle",
					},
				},
				{
					Info: BoxInfo{Offset: 7477, Size: 44, HeaderSize: 8, Type: BoxTypeHdlr()},
					Payload: &Hdlr{
						HandlerType: [4]byte{'s', 'o', 'u', 'n'},
						Name:        "SoundHandle",
					},
				},
			},
		},
		{
			name: "multi hit",
			path: BoxPath{BoxTypeMoov(), BoxTypeTrak(), BoxTypeMdia(), BoxTypeAny()},
			want: []*BoxInfoWithPayload{
				{
					Info: BoxInfo{Offset: 6702, Size: 32, HeaderSize: 8, Type: BoxTypeMdhd()},
					Payload: &Mdhd{
						Timescale:  10240,
						DurationV0: 10240,
						Language:   [3]byte{'e' - 0x60, 'n' - 0x60, 'g' - 0x60},
					},
				},
				{
					Info: BoxInfo{Offset: 6734, Size: 44, HeaderSize: 8, Type: BoxTypeHdlr()},
					Payload: &Hdlr{
						HandlerType: [4]byte{'v', 'i', 'd', 'e'},
						Name:        "VideoHandle",
					},
				},
				{
					Info:    BoxInfo{Offset: 6778, Size: 523, HeaderSize: 8, Type: BoxTypeMinf()},
					Payload: &Minf{},
				},
				{
					Info: BoxInfo{Offset: 7445, Size: 32, HeaderSize: 8, Type: BoxTypeMdhd()},
					Payload: &Mdhd{
						Timescale:  44100,
						DurationV0: 45124,
						Language:   [3]byte{'e' - 0x60, 'n' - 0x60, 'g' - 0x60},
					},
				},
				{
					Info: BoxInfo{Offset: 7477, Size: 44, HeaderSize: 8, Type: BoxTypeHdlr()},
					Payload: &Hdlr{
						HandlerType: [4]byte{'s', 'o', 'u', 'n'},
						Name:        "SoundHandle",
					},
				},
				{
					Info:    BoxInfo{Offset: 7521, Size: 624, HeaderSize: 8, Type: BoxTypeMinf()},
					Payload: &Minf{},
				},
			},
		},
	}

	for _, c := range testCases {
		t.Run(c.name, func(t *testing.T) {
			f, err := os.Open("./testdata/sample.mp4")
			require.NoError(t, err)
			defer f.Close()

			bs, err := ExtractBoxWithPayload(f, nil, c.path)
			if c.hasError {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, bs)
		})
	}
}

func TestExtractBox(t *testing.T) {
	testCases := []struct {
		name     string
		path     BoxPath
		want     []*BoxInfo
		hasError bool
	}{
		{
			name:     "empty box path",
			path:     BoxPath{},
			hasError: true,
		},
		{
			name: "invalid box path",
			path: BoxPath{BoxTypeUdta()},
			want: []*BoxInfo{},
		},
		{
			name: "top level",
			path: BoxPath{BoxTypeMoov()},
			want: []*BoxInfo{
				{Offset: 6442, Size: 1836, HeaderSize: 8, Type: BoxTypeMoov()},
			},
		},
		{
			name: "multi hit",
			path: BoxPath{BoxTypeMoov(), BoxTypeTrak(), BoxTypeTkhd()},
			want: []*BoxInfo{
				{Offset: 6566, Size: 92, HeaderSize: 8, Type: BoxTypeTkhd()},
				{Offset: 7309, Size: 92, HeaderSize: 8, Type: BoxTypeTkhd()},
			},
		},
		{
			name: "any type",
			path: BoxPath{BoxTypeMoov(), BoxTypeTrak(), BoxTypeAny()},
			want: []*BoxInfo{
				{Offset: 6566, Size: 92, HeaderSize: 8, Type: BoxTypeTkhd()},
				{Offset: 6658, Size: 36, HeaderSize: 8, Type: BoxTypeEdts()},
				{Offset: 6694, Size: 607, HeaderSize: 8, Type: BoxTypeMdia()},
				{Offset: 7309, Size: 92, HeaderSize: 8, Type: BoxTypeTkhd()},
				{Offset: 7401, Size: 36, HeaderSize: 8, Type: BoxTypeEdts()},
				{Offset: 7437, Size: 708, HeaderSize: 8, Type: BoxTypeMdia()},
			},
		},
	}

	for _, c := range testCases {
		t.Run(c.name, func(t *testing.T) {
			f, err := os.Open("./testdata/sample.mp4")
			require.NoError(t, err)
			defer f.Close()

			boxes, err := ExtractBox(f, nil, c.path)
			if c.hasError {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, boxes)
		})
	}
}

func TestExtractBoxes(t *testing.T) {
	testCases := []struct {
		name     string
		paths    []BoxPath
		want     []*BoxInfo
		hasError bool
	}{
		{
			name:  "empty path list",
			paths: []BoxPath{},
		},
		{
			name: "contains empty path",
			paths: []BoxPath{
				{BoxTypeMoov()},
				{},
			},
			hasError: true,
		},
		{
			name: "single path",
			paths: []BoxPath{
				{BoxTypeMoov(), BoxTypeUdta()},
			},
			want: []*BoxInfo{
				{Offset: 8145, Size: 133, HeaderSize: 8, Type: BoxTypeUdta()},
			},
		},
		{
			name: "multi path",
			paths: []BoxPath{
				{BoxTypeMoov()},
				{BoxTypeMoov(), BoxTypeUdta()},
			},
			want: []*BoxInfo{
				{Offset: 6442, Size: 1836, HeaderSize: 8, Type: BoxTypeMoov()},
				{Offset: 8145, Size: 133, HeaderSize: 8, Type: BoxTypeUdta()},
			},
		},
		{
			name: "multi hit",
			paths: []BoxPath{
				{BoxTypeMoov(), BoxTypeTrak(), BoxTypeTkhd()},
			},
			want: []*BoxInfo{
				{Offset: 6566, Size: 92, HeaderSize: 8, Type: BoxTypeTkhd()},
				{Offset: 7309, Size: 92, HeaderSize: 8, Type: BoxTypeTkhd()},
			},
		},
	}

	for _, c := range testCases {
		t.Run(c.name, func(t *testing.T) {
			f, err := os.Open("./testdata/sample.mp4")
			require.NoError(t, err)
			defer f.Close()

			boxes, err := ExtractBoxes(f, nil, c.paths)
			if c.hasError {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, c.want, boxes)
		})
	}
}

func TestExtractDescendantBox(t *testing.T) {
	f, err := os.Open("./testdata/sample.mp4")
	require.NoError(t, err)
	defer f.Close()

	boxes, err := ExtractBox(f, nil, BoxPath{BoxTypeMoov()})
	require.NoError(t, err)
	require.Equal(t, 1, len(boxes))

	descs, err := ExtractBox(f, boxes[0], BoxPath{BoxTypeTrak(), BoxTypeMdia()})
	require.NoError(t, err)
	require.Equal(t, 2, len(descs))
}

func TestExtractBoxWithPayload_Context(t *testing.T) {
	open := func(t *testing.T, name string) *os.File {
		f, err := os.Open("./testdata/" + name)
		require.NoError(t, err)
		t.Cleanup(func() { f.Close() })
		return f
	}

	t.Run("data under ilst", func(t *testing.T) {
		f := open(t, "sample.mp4")
		toolPath := BoxPath{BoxTypeUdta(), BoxTypeMeta(), BoxTypeIlst(), {0xA9, 't', 'o', 'o'}, BoxTypeData()}

		bs, err := ExtractBoxWithPayload(f, nil, append(BoxPath{BoxTypeMoov()}, toolPath...))
		require.NoError(t, err)
		require.Len(t, bs, 1)
		want := &Data{DataType: DataTypeStringUTF8, Data: []byte("Lavf58.29.100")}
		assert.Equal(t, want, bs[0].Payload)

		// extracting relative to a parent gives the same result
		moov, err := ExtractBox(f, nil, BoxPath{BoxTypeMoov()})
		require.NoError(t, err)
		require.Len(t, moov, 1)
		bs, err = ExtractBoxWithPayload(f, moov[0], toolPath)
		require.NoError(t, err)
		require.Len(t, bs, 1)
		assert.Equal(t, want, bs[0].Payload)
	})

	t.Run("mp4a of QuickTime file", func(t *testing.T) {
		f := open(t, "sample_qt.mp4")
		mp4aPath := BoxPath{BoxTypeMoov(), BoxTypeTrak(), BoxTypeMdia(), BoxTypeMinf(), BoxTypeStbl(), BoxTypeStsd(), BoxTypeMp4a()}

		bs, err := ExtractBoxWithPayload(f, nil, mp4aPath)
		require.NoError(t, err)
		require.Len(t, bs, 1)
		assert.Len(t, bs[0].Payload.(*AudioSampleEntry).QuickTimeData, 16)

		bs, err = ExtractBoxWithPayload(f, nil, append(mp4aPath, BoxTypeWave(), BoxTypeMp4a()))
		require.NoError(t, err)
		require.Len(t, bs, 1)
		assert.Equal(t, []byte{0, 0, 0, 0}, bs[0].Payload.(*AudioSampleEntry).QuickTimeData)
	})
}

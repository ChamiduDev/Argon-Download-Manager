package engine

import "flashget-go/internal/types"

const packetsPerSegment = 4

// BuildSegmentsAndPackets partitions size across segCount segments and packetsPerSegment packets per segment.
func BuildSegmentsAndPackets(segCount int, size int64) ([]types.Segment, []types.Packet) {
	if segCount < 1 {
		segCount = 1
	}
	if size <= 0 {
		return []types.Segment{{Offset: 0, Size: 0, Done: 0}},
			[]types.Packet{{Index: 0, Segment: 0, Offset: 0, Size: 0, Done: 0, State: types.PacketPending}}
	}

	totalPkts := segCount * packetsPerSegment
	if int64(totalPkts) > size {
		segCount = 1
		totalPkts = 1
	}

	segments := make([]types.Segment, 0, segCount)
	packets := make([]types.Packet, 0, totalPkts)
	perSeg := totalPkts / segCount
	basePktSize := size / int64(totalPkts)

	var cursor int64
	idx := 0
	for s := 0; s < segCount; s++ {
		segOffset := cursor
		var segSize int64
		for k := 0; k < perSeg; k++ {
			pktSize := basePktSize
			if idx == totalPkts-1 {
				pktSize = size - cursor
			}
			packets = append(packets, types.Packet{
				Index:   idx,
				Segment: s,
				Offset:  cursor,
				Size:    pktSize,
				Done:    0,
				State:   types.PacketPending,
			})
			cursor += pktSize
			segSize += pktSize
			idx++
		}
		segments = append(segments, types.Segment{
			Offset: segOffset,
			Size:   float64(segSize),
			Done:   0,
		})
	}
	return segments, packets
}

// SyncSegmentPackets updates packet progress and states for segment segIdx given its total done bytes.
func SyncSegmentPackets(packets []types.Packet, segIdx int, segDone int64, isDownloading bool) {
	rem := segDone
	activeSet := false
	for i := range packets {
		p := &packets[i]
		if p.Segment != segIdx {
			continue
		}
		if p.Size <= 0 {
			p.Done = rem
			if isDownloading && !activeSet {
				p.State = types.PacketActive
				activeSet = true
			} else {
				p.State = types.PacketPending
			}
			continue
		}
		if rem >= p.Size {
			p.Done = p.Size
			p.State = types.PacketDone
			rem -= p.Size
		} else if rem > 0 {
			p.Done = rem
			rem = 0
			if isDownloading && !activeSet {
				p.State = types.PacketActive
				activeSet = true
			} else {
				p.State = types.PacketPending
			}
		} else {
			p.Done = 0
			if isDownloading && !activeSet {
				p.State = types.PacketActive
				activeSet = true
			} else {
				p.State = types.PacketPending
			}
		}
	}
}

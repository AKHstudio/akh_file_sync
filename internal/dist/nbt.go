package dist

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
)

const (
	nbtTagEnd       byte = 0
	nbtTagByte      byte = 1
	nbtTagShort     byte = 2
	nbtTagInt       byte = 3
	nbtTagLong      byte = 4
	nbtTagFloat     byte = 5
	nbtTagDouble    byte = 6
	nbtTagByteArray byte = 7
	nbtTagString    byte = 8
	nbtTagList      byte = 9
	nbtTagCompound  byte = 10
	nbtTagIntArray  byte = 11
	nbtTagLongArray byte = 12

	defaultBedrockLevelDatVersion uint32 = 10
	maxNBTDepth                          = 512
)

type nbtCursor struct {
	data []byte
	pos  int
}

func (c *nbtCursor) remaining() int {
	return len(c.data) - c.pos
}

func (c *nbtCursor) readByte() (byte, error) {
	if c.remaining() < 1 {
		return 0, ioErrUnexpectedEOF("byte")
	}
	b := c.data[c.pos]
	c.pos++
	return b, nil
}

func (c *nbtCursor) readUint16LE() (uint16, error) {
	if c.remaining() < 2 {
		return 0, ioErrUnexpectedEOF("uint16")
	}
	v := binary.LittleEndian.Uint16(c.data[c.pos : c.pos+2])
	c.pos += 2
	return v, nil
}

func (c *nbtCursor) readInt32LE() (int32, error) {
	if c.remaining() < 4 {
		return 0, ioErrUnexpectedEOF("int32")
	}
	v := int32(binary.LittleEndian.Uint32(c.data[c.pos : c.pos+4]))
	c.pos += 4
	return v, nil
}

func (c *nbtCursor) readString() (string, error) {
	n, err := c.readUint16LE()
	if err != nil {
		return "", err
	}
	if c.remaining() < int(n) {
		return "", ioErrUnexpectedEOF("string")
	}
	s := string(c.data[c.pos : c.pos+int(n)])
	c.pos += int(n)
	return s, nil
}

func (c *nbtCursor) skip(n int) error {
	if n < 0 || c.remaining() < n {
		return ioErrUnexpectedEOF("bytes")
	}
	c.pos += n
	return nil
}

func ioErrUnexpectedEOF(what string) error {
	return fmt.Errorf("unexpected EOF while reading NBT %s", what)
}

func (c *nbtCursor) skipPayload(tagType byte, depth int) error {
	if depth > maxNBTDepth {
		return fmt.Errorf("NBT nesting depth exceeds %d", maxNBTDepth)
	}
	switch tagType {
	case nbtTagEnd:
		return nil
	case nbtTagByte:
		return c.skip(1)
	case nbtTagShort:
		return c.skip(2)
	case nbtTagInt, nbtTagFloat:
		return c.skip(4)
	case nbtTagLong, nbtTagDouble:
		return c.skip(8)
	case nbtTagByteArray:
		count, err := c.readInt32LE()
		if err != nil {
			return err
		}
		if count < 0 {
			return fmt.Errorf("invalid NBT byte array length %d", count)
		}
		return c.skip(int(count))
	case nbtTagString:
		n, err := c.readUint16LE()
		if err != nil {
			return err
		}
		return c.skip(int(n))
	case nbtTagList:
		elemType, err := c.readByte()
		if err != nil {
			return err
		}
		count, err := c.readInt32LE()
		if err != nil {
			return err
		}
		if count < 0 {
			return fmt.Errorf("invalid NBT list length %d", count)
		}
		if count == 0 {
			return nil
		}
		if elemType == nbtTagEnd {
			return fmt.Errorf("non-empty NBT list has TAG_End element type (count=%d)", count)
		}
		for i := int32(0); i < count; i++ {
			if err := c.skipPayload(elemType, depth+1); err != nil {
				return err
			}
		}
		return nil
	case nbtTagCompound:
		for {
			childType, err := c.readByte()
			if err != nil {
				return err
			}
			if childType == nbtTagEnd {
				return nil
			}
			if _, err := c.readString(); err != nil {
				return err
			}
			if err := c.skipPayload(childType, depth+1); err != nil {
				return err
			}
		}
	case nbtTagIntArray:
		count, err := c.readInt32LE()
		if err != nil {
			return err
		}
		if count < 0 {
			return fmt.Errorf("invalid NBT int array length %d", count)
		}
		if int64(count)*4 > int64(c.remaining()) {
			return ioErrUnexpectedEOF("int array")
		}
		return c.skip(int(count) * 4)
	case nbtTagLongArray:
		count, err := c.readInt32LE()
		if err != nil {
			return err
		}
		if count < 0 {
			return fmt.Errorf("invalid NBT long array length %d", count)
		}
		if int64(count)*8 > int64(c.remaining()) {
			return ioErrUnexpectedEOF("long array")
		}
		return c.skip(int(count) * 8)
	default:
		return fmt.Errorf("unknown NBT tag type %d", tagType)
	}
}

type levelDatScan struct {
	storageVersion uint32
	declaredLen    uint32
	payload        []byte
	rootEndPos     int
	foundLevelName bool
	levelName      string
	valStart       int
	valEnd         int
}

func scanLevelDat(data []byte) (levelDatScan, error) {
	if len(data) < 8 {
		return levelDatScan{}, fmt.Errorf("invalid level.dat: file too short (%d bytes)", len(data))
	}
	storageVersion := binary.LittleEndian.Uint32(data[0:4])
	declaredLen := binary.LittleEndian.Uint32(data[4:8])
	if declaredLen == 0 {
		return levelDatScan{}, errors.New("invalid level.dat: declared NBT payload length is 0")
	}
	if uint64(len(data)) < 8+uint64(declaredLen) {
		return levelDatScan{}, fmt.Errorf("invalid level.dat: truncated payload (have %d bytes, header declares %d)", len(data)-8, declaredLen)
	}

	payload := data[8 : 8+declaredLen]
	c := &nbtCursor{data: payload}

	rootType, err := c.readByte()
	if err != nil {
		return levelDatScan{}, fmt.Errorf("invalid level.dat: %w", err)
	}
	if rootType != nbtTagCompound {
		return levelDatScan{}, fmt.Errorf("invalid level.dat: root tag type is %d, expected TAG_Compound (10)", rootType)
	}
	if _, err := c.readString(); err != nil {
		return levelDatScan{}, fmt.Errorf("invalid level.dat root name: %w", err)
	}

	res := levelDatScan{
		storageVersion: storageVersion,
		declaredLen:    declaredLen,
		payload:        payload,
	}

	for {
		tagPos := c.pos
		tagType, err := c.readByte()
		if err != nil {
			return levelDatScan{}, fmt.Errorf("invalid level.dat: %w", err)
		}
		if tagType == nbtTagEnd {
			res.rootEndPos = tagPos
			return res, nil
		}
		name, err := c.readString()
		if err != nil {
			return levelDatScan{}, fmt.Errorf("invalid level.dat tag name: %w", err)
		}

		if name == "LevelName" {
			if tagType != nbtTagString {
				return levelDatScan{}, fmt.Errorf("invalid level.dat: LevelName tag type is %d, expected TAG_String (8)", tagType)
			}
			valStart := c.pos
			val, err := c.readString()
			if err != nil {
				return levelDatScan{}, fmt.Errorf("invalid level.dat LevelName value: %w", err)
			}
			res.foundLevelName = true
			res.levelName = val
			res.valStart = valStart
			res.valEnd = c.pos
			continue
		}

		if err := c.skipPayload(tagType, 1); err != nil {
			return levelDatScan{}, fmt.Errorf("invalid level.dat tag %q: %w", name, err)
		}
	}
}

// rewriteLevelDatBytes updates the root LevelName string tag in a Bedrock
// little-endian level.dat buffer and recalculates the 8-byte little-endian header.
func rewriteLevelDatBytes(data []byte, newLevelName string) ([]byte, error) {
	if len(newLevelName) > math.MaxUint16 {
		return nil, fmt.Errorf("LevelName too long (%d bytes, max %d)", len(newLevelName), math.MaxUint16)
	}

	scan, err := scanLevelDat(data)
	if err != nil {
		return nil, err
	}

	var newPayload []byte
	if scan.foundLevelName {
		encodedVal := make([]byte, 2+len(newLevelName))
		binary.LittleEndian.PutUint16(encodedVal[0:2], uint16(len(newLevelName)))
		copy(encodedVal[2:], newLevelName)

		newPayload = make([]byte, 0, len(scan.payload)-(scan.valEnd-scan.valStart)+len(encodedVal))
		newPayload = append(newPayload, scan.payload[:scan.valStart]...)
		newPayload = append(newPayload, encodedVal...)
		newPayload = append(newPayload, scan.payload[scan.valEnd:]...)
	} else {
		const fieldName = "LevelName"
		entry := make([]byte, 1+2+len(fieldName)+2+len(newLevelName))
		entry[0] = nbtTagString
		binary.LittleEndian.PutUint16(entry[1:3], uint16(len(fieldName)))
		copy(entry[3:3+len(fieldName)], fieldName)
		off := 3 + len(fieldName)
		binary.LittleEndian.PutUint16(entry[off:off+2], uint16(len(newLevelName)))
		copy(entry[off+2:], newLevelName)

		newPayload = make([]byte, 0, len(scan.payload)+len(entry))
		newPayload = append(newPayload, scan.payload[:scan.rootEndPos]...)
		newPayload = append(newPayload, entry...)
		newPayload = append(newPayload, scan.payload[scan.rootEndPos:]...)
	}

	if uint64(len(newPayload)) > math.MaxUint32 {
		return nil, fmt.Errorf("level.dat payload exceeds uint32 max length (%d)", len(newPayload))
	}

	storageVersion := scan.storageVersion
	if storageVersion == 0 {
		storageVersion = defaultBedrockLevelDatVersion
	}

	out := make([]byte, 8+len(newPayload))
	binary.LittleEndian.PutUint32(out[0:4], storageVersion)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(newPayload)))
	copy(out[8:], newPayload)
	return out, nil
}

func rewriteLevelDatFile(datPath, newLevelName string) error {
	raw, err := os.ReadFile(datPath)
	if err != nil {
		return fmt.Errorf("failed to read %q: %w", datPath, err)
	}
	updated, err := rewriteLevelDatBytes(raw, newLevelName)
	if err != nil {
		return fmt.Errorf("failed to rewrite %q: %w", datPath, err)
	}
	if err := os.WriteFile(datPath, updated, 0o644); err != nil {
		return fmt.Errorf("failed to write %q: %w", datPath, err)
	}
	return nil
}

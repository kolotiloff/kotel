package supervisor

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// GGUFInfo describes lightweight metadata parsed from a .gguf model header.
type GGUFInfo struct {
	Path          string `json:"path"`
	Name          string `json:"name,omitempty"`
	Architecture  string `json:"architecture,omitempty"`
	ContextLength int    `json:"context_length,omitempty"`
	FileSizeBytes int64  `json:"file_size_bytes,omitempty"`
}

const (
	ggufTypeUint8   = 0
	ggufTypeInt8    = 1
	ggufTypeUint16  = 2
	ggufTypeInt16   = 3
	ggufTypeUint32  = 4
	ggufTypeInt32   = 5
	ggufTypeFloat32 = 6
	ggufTypeBool    = 7
	ggufTypeString  = 8
	ggufTypeArray   = 9
	ggufTypeUint64  = 10
	ggufTypeInt64   = 11
	ggufTypeFloat64 = 12
)

// InspectGGUF reads the binary header of a .gguf file and extracts its name,
// architecture, and native context_length without loading tensor weights.
func InspectGGUF(path string) (GGUFInfo, error) {
	clean := strings.TrimSpace(path)
	if clean == "" {
		return GGUFInfo{}, errors.New("укажите путь к файлу модели")
	}
	st, err := os.Stat(clean)
	if err != nil {
		return GGUFInfo{}, fmt.Errorf("не удалось открыть файл модели: %w", err)
	}
	if st.IsDir() {
		return GGUFInfo{}, errors.New("указана папка, а нужен файл .gguf")
	}
	f, err := os.Open(clean)
	if err != nil {
		return GGUFInfo{}, fmt.Errorf("не удалось открыть файл модели: %w", err)
	}
	defer f.Close()

	info := GGUFInfo{
		Path:          clean,
		FileSizeBytes: st.Size(),
	}
	r := bufio.NewReaderSize(f, 64*1024)

	var magic [4]byte
	if _, err := io.ReadFull(r, magic[:]); err != nil {
		return info, fmt.Errorf("не удалось прочитать заголовок файла: %w", err)
	}
	if string(magic[:]) != "GGUF" {
		return info, errors.New("файл не является корректным GGUF")
	}
	var version uint32
	var tensorCount, kvCount uint64
	if err := binary.Read(r, binary.LittleEndian, &version); err != nil {
		return info, err
	}
	if version < 2 || version > 3 {
		return info, fmt.Errorf("неподдерживаемая версия GGUF: %d", version)
	}
	if err := binary.Read(r, binary.LittleEndian, &tensorCount); err != nil {
		return info, err
	}
	if err := binary.Read(r, binary.LittleEndian, &kvCount); err != nil {
		return info, err
	}
	if kvCount > 65536 {
		return info, errors.New("слишком много метаданных в заголовке GGUF")
	}

	var fallbackContext int
	for i := uint64(0); i < kvCount; i++ {
		key, err := readGGUFString(r)
		if err != nil {
			break
		}
		var valType uint32
		if err := binary.Read(r, binary.LittleEndian, &valType); err != nil {
			break
		}
		switch {
		case key == "general.name" && valType == ggufTypeString:
			s, err := readGGUFString(r)
			if err != nil {
				return info, err
			}
			info.Name = strings.TrimSpace(s)
		case key == "general.architecture" && valType == ggufTypeString:
			s, err := readGGUFString(r)
			if err != nil {
				return info, err
			}
			info.Architecture = strings.TrimSpace(s)
		case strings.HasSuffix(key, ".context_length"):
			n, ok, err := readGGUFIntValue(r, valType)
			if err != nil {
				return info, err
			}
			if ok && n > 0 {
				if info.Architecture != "" && key == info.Architecture+".context_length" {
					info.ContextLength = n
				} else if fallbackContext == 0 {
					fallbackContext = n
				}
			}
		default:
			if err := skipGGUFValue(r, valType); err != nil {
				break
			}
		}
	}
	if info.ContextLength == 0 {
		info.ContextLength = fallbackContext
	}
	if info.Name == "" {
		base := filepath.Base(clean)
		info.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return info, nil
}

// InspectLocalModel implements the control handler for reading GGUF metadata
// when a user selects a model file in the UI.
func (s *Supervisor) InspectLocalModel(path string) (any, error) {
	return InspectGGUF(path)
}

func readGGUFString(r *bufio.Reader) (string, error) {
	var n uint64
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return "", err
	}
	if n > 16*1024*1024 {
		return "", errors.New("строка метаданных GGUF слишком длинная")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}

func readGGUFIntValue(r *bufio.Reader, valType uint32) (int, bool, error) {
	switch valType {
	case ggufTypeUint32:
		var v uint32
		err := binary.Read(r, binary.LittleEndian, &v)
		return int(v), err == nil, err
	case ggufTypeInt32:
		var v int32
		err := binary.Read(r, binary.LittleEndian, &v)
		return int(v), err == nil, err
	case ggufTypeUint64:
		var v uint64
		err := binary.Read(r, binary.LittleEndian, &v)
		return int(v), err == nil, err
	case ggufTypeInt64:
		var v int64
		err := binary.Read(r, binary.LittleEndian, &v)
		return int(v), err == nil, err
	default:
		return 0, false, skipGGUFValue(r, valType)
	}
}

func ggufScalarSize(valType uint32) (int64, bool) {
	switch valType {
	case ggufTypeUint8, ggufTypeInt8, ggufTypeBool:
		return 1, true
	case ggufTypeUint16, ggufTypeInt16:
		return 2, true
	case ggufTypeUint32, ggufTypeInt32, ggufTypeFloat32:
		return 4, true
	case ggufTypeUint64, ggufTypeInt64, ggufTypeFloat64:
		return 8, true
	default:
		return 0, false
	}
}

func skipGGUFValue(r *bufio.Reader, valType uint32) error {
	if sz, ok := ggufScalarSize(valType); ok {
		_, err := io.CopyN(io.Discard, r, sz)
		return err
	}
	if valType == ggufTypeString {
		var n uint64
		if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
			return err
		}
		_, err := io.CopyN(io.Discard, r, int64(n))
		return err
	}
	if valType == ggufTypeArray {
		var elemType uint32
		var count uint64
		if err := binary.Read(r, binary.LittleEndian, &elemType); err != nil {
			return err
		}
		if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
			return err
		}
		if sz, ok := ggufScalarSize(elemType); ok {
			_, err := io.CopyN(io.Discard, r, int64(count)*sz)
			return err
		}
		for i := uint64(0); i < count; i++ {
			if err := skipGGUFValue(r, elemType); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("неизвестный тип GGUF: %d", valType)
}

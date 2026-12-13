package benchmarks

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	parquet "github.com/fraugster/parquet-go"
)

// Only these immutable, authenticated sources can be installed. Never evaluate
// upstream scripts or parse a user-supplied file before checking its digest.
type Pack struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	Count        int    `json:"count"`
	Size         int64  `json:"size"`
	Version      string `json:"version"`
	Source       string `json:"source"`
	Filename     string `json:"filename"`
	Installed    bool   `json:"installed"`
	Partial      bool   `json:"partial,omitempty"`
	hash, output string
}

var packs = []Pack{
	{Key: "hle", Name: "Humanity’s Last Exam", Count: 2500, Size: 274276147, Version: "5a81a4c7271a2a2a312b9a690f0c2fde837e4c29", Source: "https://huggingface.co/datasets/cais/hle", Filename: "data/test-00000-of-00001.parquet", hash: "6d0ee0602e8aea6b159509577e884f48ecac7b8e3f6822a35f51335a446c726a", output: "hle-v1.zip"},
	{Key: "gpqa", Name: "GPQA Diamond", Count: 198, Size: 1373492, Version: "83022cefff930aea54f654c0b282e74b9eeda5c6", Source: "https://huggingface.co/datasets/Idavidrein/gpqa", Filename: "gpqa_diamond.csv", hash: "41d1213cd7a4998605a26c2798500652572007161b3a92817ba46b35befcd305", output: "gpqa-diamond.json"},
}

func Packs(root string) []Pack {
	result := append([]Pack(nil), packs...)
	for i, p := range result {
		dir := filepath.Join(root, "benchmark-data")
		if p.Key == "hle" {
			result[i].Installed = len(readHLE(filepath.Join(dir, p.output))) == 2500
			rows, _ := privateRows(filepath.Join(dir, "hle-mc.json"))
			result[i].Partial = !result[i].Installed && len(rows) > 0
		} else {
			rows, _ := privateRows(filepath.Join(dir, p.output))
			result[i].Installed = len(rows) == p.Count
		}
	}
	return result
}

func packByKey(key string) (Pack, error) {
	for _, p := range packs {
		if p.Key == key {
			return p, nil
		}
	}
	return Pack{}, errors.New("неизвестный набор")
}

func packDir(root string) (string, error) {
	if root == "" {
		return "", errors.New("нет папки профиля")
	}
	dir := filepath.Join(root, "benchmark-data")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return "", errors.New("недоступна папка наборов")
	}
	return dir, nil
}

func RemovePack(root, key string) error {
	p, err := packByKey(key)
	if err != nil {
		return err
	}
	dir, err := packDir(root)
	if err != nil {
		return err
	}
	names := []string{p.output}
	if key == "hle" {
		names = append(names, "hle-mc.json")
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		st, e := os.Lstat(path)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !st.Mode().IsRegular() {
			return errors.New("не удалось проверить файл набора")
		}
		if e = os.Remove(path); e != nil {
			return e
		}
	}
	return nil
}

func DownloadPack(ctx context.Context, root, key, token string, progress func(int64)) error {
	p, err := packByKey(key)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(token, "hf_") || strings.ContainsAny(token, " \r\n\t") {
		return errors.New("нужен токен Hugging Face с правом чтения")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Source+"/resolve/"+p.Version+"/"+p.Filename, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 8 {
			return errors.New("недопустимое перенаправление")
		}
		if r.URL.Host != req.URL.Host {
			r.Header.Del("Authorization")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("не удалось подключиться к Hugging Face")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return errors.New("примите условия на Hugging Face и проверьте права токена")
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("Hugging Face · HTTP %d", resp.StatusCode)
	}
	return InstallPack(ctx, root, key, resp.Body, progress)
}

func InstallPack(ctx context.Context, root, key string, input io.Reader, progress func(int64)) error {
	p, err := packByKey(key)
	if err != nil {
		return err
	}
	dir, err := packDir(root)
	if err != nil {
		return err
	}
	file := filepath.Join(dir, p.output)
	if _, e := os.Lstat(file); !os.IsNotExist(e) {
		return errors.New("файл набора уже существует")
	}
	raw, err := os.CreateTemp(dir, ".source-*")
	if err != nil {
		return err
	}
	defer os.Remove(raw.Name())
	defer raw.Close()
	digest := sha256.New()
	buf := make([]byte, 256<<10)
	src := io.LimitReader(input, p.Size+1)
	dst := io.MultiWriter(raw, digest)
	var size int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, e := src.Read(buf)
		if n > 0 {
			if _, err := dst.Write(buf[:n]); err != nil {
				return err
			}
			size += int64(n)
			if progress != nil {
				progress(size)
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return errors.New("загрузка прервана")
		}
	}
	if size != p.Size || fmt.Sprintf("%x", digest.Sum(nil)) != p.hash {
		return errors.New("файл не соответствует поддерживаемой версии набора")
	}
	if _, err = raw.Seek(0, 0); err != nil {
		return err
	}
	out, err := os.CreateTemp(dir, ".pack-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	defer out.Close()
	if key == "hle" {
		err = convertHLE(ctx, raw, out)
	} else {
		err = convertGPQA(raw, out)
	}
	if err != nil {
		return fmt.Errorf("не удалось подготовить набор %s: %w", p.Name, err)
	}
	if err = out.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if key == "hle" {
		if len(readHLE(out.Name())) != p.Count {
			return errors.New("не удалось проверить HLE")
		}
	} else if rows, _ := privateRows(out.Name()); len(rows) != p.Count {
		return errors.New("не удалось проверить GPQA")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(out.Name(), file)
}

func hashKey(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func orderRows(rows []sample) {
	sort.Slice(rows, func(i, j int) bool { return hashKey("kotel-v4/"+rows[i].ID) < hashKey("kotel-v4/"+rows[j].ID) })
}

func convertGPQA(src io.Reader, dst io.Writer) error {
	r := csv.NewReader(src)
	records, err := r.ReadAll()
	if err != nil {
		return err
	}
	columns := map[string]int{}
	for i, h := range records[0] {
		columns[strings.TrimPrefix(h, "\ufeff")] = i
	}
	rows := make([]sample, 0, 198)
	for _, record := range records[1:] {
		value := func(k string) string { return strings.TrimSpace(record[columns[k]]) }
		q, correct := value("Question"), value("Correct Answer")
		choices := []string{correct, value("Incorrect Answer 1"), value("Incorrect Answer 2"), value("Incorrect Answer 3")}
		sort.SliceStable(choices, func(i, j int) bool { return hashKey(q+choices[i]) < hashKey(q+choices[j]) })
		row := sample{ID: hashKey(q)[:16], Input: q + "\n"}
		for i, v := range choices {
			row.Input += fmt.Sprintf("\n%c. %s", 'A'+i, v)
			if v == correct {
				row.Answer, _ = json.Marshal(string(rune('A' + i)))
			}
		}
		rows = append(rows, row)
	}
	return writeRows(dst, rows)
}

// Use the same normalized text-only representation as the offline importer.
func writeRows(dst io.Writer, rows []sample) error {
	orderRows(rows)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rows); err != nil {
		return err
	}
	_, err := dst.Write(bytes.TrimSpace(buf.Bytes()))
	return err
}

func convertHLE(ctx context.Context, src io.ReadSeeker, dst io.Writer) error {
	r, err := parquet.NewFileReader(src, "id", "question", "answer_type", "answer", "image")
	if err != nil {
		return err
	}
	archive := zip.NewWriter(dst)
	rows := make([]sample, 0, 2500)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		record, e := r.NextRow()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		text := func(key string) string { b, _ := record[key].([]byte); return strings.TrimSpace(string(b)) }
		answer, _ := json.Marshal(text("answer"))
		row := sample{ID: text("id"), Input: text("question"), Answer: answer, Free: text("answer_type") == "exactMatch"}
		if image := text("image"); image != "" {
			_, data, _ := strings.Cut(image, ",")
			bin, e := base64.StdEncoding.DecodeString(data)
			if e != nil {
				return e
			}
			row.Image = hashKey(data)
			w, e := archive.CreateHeader(&zip.FileHeader{Name: row.ID, Method: zip.Store})
			if e != nil {
				return e
			}
			if _, e = w.Write(bin); e != nil {
				return e
			}
		}
		rows = append(rows, row)
	}
	w, e := archive.Create("questions.json")
	if e != nil {
		return e
	}
	if e = writeRows(w, rows); e != nil {
		return e
	}
	return archive.Close()
}

func readHLE(path string) []sample {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 300<<20 {
		return nil
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil
	}
	defer z.Close()
	if len(z.File) != 343 {
		return nil
	}
	f, err := z.Open("questions.json")
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 16<<20))
	if err != nil {
		return nil
	}
	var rows []sample
	if json.Unmarshal(data, &rows) != nil || len(rows) != 2500 {
		return nil
	}
	seen := map[string]bool{}
	var free, images, choices int
	for i := range rows {
		row := &rows[i]
		var answer string
		if seen[row.ID] || len(row.ID) != 24 || row.Input == "" || json.Unmarshal(row.Answer, &answer) != nil || answer == "" {
			return nil
		}
		seen[row.ID] = true
		if row.Free {
			free++
		}
		if row.Image != "" {
			images++
			row.pack = path
			if !row.Free {
				choices++
			}
		}
	}
	if free != 1909 || images != 342 || choices != 78 {
		return nil
	}
	return rows
}

func (r sample) readImage() ([]byte, error) {
	z, err := zip.OpenReader(r.pack)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	f, err := z.Open(r.ID)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 6<<20))
	if err != nil || hashKey(base64.StdEncoding.EncodeToString(data)) != r.Image {
		return nil, errors.New("изображение HLE повреждено")
	}
	return data, nil
}

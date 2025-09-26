package test

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"os"
	"testing"
)

// 分片大小
const CHUNK_SIZE = 1024 * 1024 * 3 // 1MB

// 文件分片
func TestGenChunkFile(t *testing.T) {
	fileInfo, err := os.Stat("test.flac")
	if err != nil {
		t.Fatal(err)
	}
	chunkNum := int(math.Ceil(float64(fileInfo.Size()) / CHUNK_SIZE))
	chunkFile, err := os.OpenFile("test.flac", os.O_RDONLY, 0666)

	if err != nil {
		t.Fatal(err)
	}
	defer chunkFile.Close()

	for i := 0; i < chunkNum; i++ {
		var chunkData []byte
		if i == chunkNum-1 {
			size := int(fileInfo.Size()) - i*CHUNK_SIZE
			chunkData = make([]byte, size)
		} else {
			chunkData = make([]byte, CHUNK_SIZE)
		}

		chunkFile.Seek(int64(i)*CHUNK_SIZE, 0)

		_, err = chunkFile.Read(chunkData)
		if err != nil {
			t.Fatal(err)
		}
		tempfile, err := os.Create("./temp/" + fmt.Sprintf("chunk_%d.flac", i))
		if err != nil {
			t.Fatal(err)
		}
		_, err = tempfile.Write(chunkData)
		if err != nil {
			t.Fatal(err)
		}
		tempfile.Close()
	}
}

// 文件合并
func TestMergeChunkFile(t *testing.T) {
	// 打开目标文件（覆盖写）
	dst, err := os.OpenFile("test2.flac", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0666)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()

	// 获取原始文件大小，计算分片数
	fileInfo, err := os.Stat("test.flac")
	if err != nil {
		t.Fatal(err)
	}
	chunkNum := int(math.Ceil(float64(fileInfo.Size()) / CHUNK_SIZE))

	// 逐个分片合并
	for i := 0; i < chunkNum; i++ {
		chunkPath := fmt.Sprintf("./temp/chunk_%d.flac", i)
		src, err := os.Open(chunkPath)
		if err != nil {
			t.Fatalf("打开分片失败: %s, err: %v", chunkPath, err)
		}

		// 将分片内容拷贝到目标文件
		_, err = io.Copy(dst, src)
		src.Close() // ⚠️ 及时关闭
		if err != nil {
			t.Fatalf("写入分片失败: %s, err: %v", chunkPath, err)
		}
		t.Logf("分片 %d 合并完成", i)
	}

	t.Log("所有分片合并完成 ✅")
	// 文件一致性校验
	origMD5, err := FileMD5("test.flac")
	if err != nil {
		t.Fatal(err)
	}
	mergedMD5, err := FileMD5("test2.flac")
	if err != nil {
		t.Fatal(err)
	}

	if origMD5 != mergedMD5 {
		t.Fatalf("MD5 校验失败 ❌: 原始=%s, 合并=%s", origMD5, mergedMD5)
	} else {
		t.Logf("MD5 校验成功 ✅: %s", origMD5)
	}
}

func FileMD5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

#!/usr/bin/env python3
# -*- coding: utf-8 -*-

import os
import sys
import hashlib
import requests
import json

# 配置
BASE_URL = "http://localhost:8080/api/v1"
CHUNK_SIZE = 3 * 1024 * 1024  # 3MB chunks


def calculate_md5(file_path):
    """计算文件的MD5值"""
    hash_md5 = hashlib.md5()
    with open(file_path, "rb") as f:
        for chunk in iter(lambda: f.read(4096), b""):
            hash_md5.update(chunk)
    return hash_md5.hexdigest()


def split_file(file_path, chunk_size):
    """分割文件为多个分片"""
    chunk_paths = []
    with open(file_path, "rb") as f:
        index = 1  # 从1开始索引
        while True:
            chunk_data = f.read(chunk_size)
            if not chunk_data:
                break
            chunk_path = f"{file_path}.part{index}"
            with open(chunk_path, "wb") as chunk_file:
                chunk_file.write(chunk_data)
            chunk_paths.append(chunk_path)
            index += 1
    return chunk_paths


def calculate_chunk_md5(chunk_path):
    """计算分片的MD5值"""
    return calculate_md5(chunk_path)


def main():
    if len(sys.argv) < 3:
        print("Usage: python test_chunk_upload.py <file_path> <jwt_token> [--folder-id=<folder_id>]")
        sys.exit(1)

    file_path = sys.argv[1]
    jwt_token = sys.argv[2]
    
    # 解析可选的文件夹ID参数
    folder_id = 2  # 默认设置为2
    if len(sys.argv) > 3 and sys.argv[3].startswith("--folder-id="):
        folder_id = int(sys.argv[3].split("=")[1])

    print(f"开始测试分片上传: {file_path}")
    
    # 1. 计算文件MD5
    file_md5 = calculate_md5(file_path)
    print(f"文件MD5: {file_md5}")
    
    # 获取文件大小
    file_size = os.path.getsize(file_path)
    print(f"文件大小: {file_size} bytes")
    
    # 2. 分割文件
    print("正在分割文件...")
    chunk_paths = split_file(file_path, CHUNK_SIZE)
    print(f"文件已分割为 {len(chunk_paths)} 个分片")
    
    # 3. 初始化上传
    print("正在初始化上传...")
    headers = {
        "Authorization": f"Bearer {jwt_token}"
    }
    
    prepare_data = {
        "file_name": os.path.basename(file_path),
        "file_size": file_size,
        "md5": file_md5,
        "folder_id": folder_id
    }
    
    response = requests.post(
        f"{BASE_URL}/files/upload/prepare",
        headers=headers,
        json=prepare_data
    )
    
    if response.status_code != 200:
        print(f"初始化上传失败: {response.status_code} - {response.text}")
        return
    
    prepare_response = response.json()
    print(f"初始化响应: {json.dumps(prepare_response, indent=2, ensure_ascii=False)}")
    
    # 如果是秒传，直接结束
    if prepare_response.get("existed"):
        print(f"文件已存在，秒传成功，文件ID: {prepare_response['file_id']}")
        return
    
    # 4. 获取上传参数
    session_id = prepare_response["session_id"]
    chunk_count = prepare_response["chunk_count"]
    missing_chunks = prepare_response["missing_chunks"]
    
    print(f"会话ID: {session_id}")
    print(f"需要上传的分片: {missing_chunks}")
    
    # 5. 上传分片
    # 调整索引以匹配分片文件名（从1开始）
    for chunk_index in missing_chunks:
        adjusted_index = chunk_index + 1
        chunk_path = f"{file_path}.part{adjusted_index}"
        if not os.path.exists(chunk_path):
            print(f"分片文件不存在: {chunk_path}")
            continue
            
        chunk_md5 = calculate_chunk_md5(chunk_path)
        print(f"正在上传分片 {chunk_index} (文件名索引: {adjusted_index})...")
        
        with open(chunk_path, "rb") as f:
            files = {"chunk": f}
            data = {
                "session_id": session_id,
                "chunk_index": chunk_index,  # 使用原始索引（从0开始）
                "chunk_md5": chunk_md5
            }
            
            response = requests.post(
                f"{BASE_URL}/files/upload/chunk",
                headers=headers,
                data=data,
                files=files
            )
            
            if response.status_code != 200:
                print(f"上传分片 {chunk_index} 失败: {response.status_code} - {response.text}")
                return
            
            chunk_response = response.json()
            print(f"分片 {chunk_index} 上传结果: {chunk_response}")
    
    # 6. 查询上传进度
    print("查询上传进度...")
    response = requests.get(
        f"{BASE_URL}/files/upload/progress/{session_id}",
        headers=headers
    )
    
    if response.status_code == 200:
        progress_response = response.json()
        print(f"上传进度: {json.dumps(progress_response, indent=2, ensure_ascii=False)}")
    else:
        print(f"查询进度失败: {response.status_code} - {response.text}")
    
    # 7. 完成上传
    print("正在完成上传...")
    complete_data = {
        "session_id": session_id,
        "folder_id": folder_id
    }
    
    response = requests.post(
        f"{BASE_URL}/files/upload/complete",
        headers=headers,
        json=complete_data
    )
    
    if response.status_code != 200:
        print(f"完成上传失败: {response.status_code} - {response.text}")
        return
        
    complete_response = response.json()
    print(f"完成上传结果: {json.dumps(complete_response, indent=2, ensure_ascii=False)}")
    
    # 8. 清理分片文件
    print("正在清理分片文件...")
    for chunk_path in chunk_paths:
        if os.path.exists(chunk_path):
            os.remove(chunk_path)
    
    print("测试完成!")


if __name__ == "__main__":
    main()
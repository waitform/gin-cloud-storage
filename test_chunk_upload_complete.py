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
    """计算分片文件的MD5值"""
    return calculate_md5(chunk_path)


def initialize_upload(file_path, file_size, file_md5, jwt_token, folder_id):
    """初始化上传"""
    url = f"{BASE_URL}/files/upload/prepare"
    headers = {
        "Authorization": f"Bearer {jwt_token}"
    }
    data = {
        "file_name": os.path.basename(file_path),
        "file_size": file_size,
        "md5": file_md5,
        "folder_id": folder_id
    }
    response = requests.post(url, headers=headers, json=data)
    return response


def upload_chunk(session_id, chunk_index, chunk_path, jwt_token):
    """上传分片"""
    url = f"{BASE_URL}/files/upload/chunk"
    headers = {
        "Authorization": f"Bearer {jwt_token}"
    }
    chunk_md5 = calculate_chunk_md5(chunk_path)
    files = {
        "chunk": (os.path.basename(chunk_path), open(chunk_path, "rb"))
    }
    data = {
        "session_id": session_id,
        "chunk_index": chunk_index,
        "chunk_md5": chunk_md5
    }
    response = requests.post(url, headers=headers, data=data, files=files)
    files["chunk"][1].close()  # 关闭文件
    return response


def get_upload_progress(session_id, jwt_token):
    """获取上传进度"""
    url = f"{BASE_URL}/files/upload/progress/{session_id}"
    headers = {
        "Authorization": f"Bearer {jwt_token}"
    }
    response = requests.get(url, headers=headers)
    return response


def complete_upload(session_id, folder_id, jwt_token):
    """完成上传"""
    url = f"{BASE_URL}/files/upload/complete"
    headers = {
        "Authorization": f"Bearer {jwt_token}",
        "Content-Type": "application/json"
    }
    data = {
        "session_id": session_id,
        "folder_id": folder_id
    }
    response = requests.post(url, headers=headers, json=data)
    return response


def main():
    if len(sys.argv) < 3:
        print("使用方法: python test_chunk_upload_complete.py <文件路径> <JWT令牌> [--folder-id=<文件夹ID>]")
        sys.exit(1)

    file_path = sys.argv[1]
    jwt_token = sys.argv[2]
    
    # 解析可选的文件夹ID参数
    folder_id = 2  # 默认设置为2
    if len(sys.argv) > 3 and sys.argv[3].startswith("--folder-id="):
        folder_id = int(sys.argv[3].split("=")[1])

    print(f"开始测试分片上传: {file_path}")
    
    # 计算文件MD5
    file_md5 = calculate_md5(file_path)
    print(f"文件MD5: {file_md5}")
    
    # 获取文件大小
    file_size = os.path.getsize(file_path)
    print(f"文件大小: {file_size} bytes")
    
    # 分割文件
    print("正在分割文件...")
    chunk_paths = split_file(file_path, CHUNK_SIZE)
    print(f"文件已分割为 {len(chunk_paths)} 个分片")
    
    try:
        # 初始化上传
        print("正在初始化上传...")
        init_response = initialize_upload(file_path, file_size, file_md5, jwt_token, folder_id)
        if init_response.status_code != 200:
            print(f"初始化失败: {init_response.status_code} - {init_response.text}")
            return
            
        init_data = init_response.json()
        print(f"初始化响应: {json.dumps(init_data, indent=2, ensure_ascii=False)}")
        
        session_id = init_data["session_id"]
        missing_chunks = init_data["missing_chunks"]
        
        print(f"会话ID: {session_id}")
        print(f"需要上传的分片: {missing_chunks}")
        
        # 检查是否文件已存在（秒传）
        if init_data["existed"]:
            print("文件已存在，使用秒传功能")
        else:
            # 上传分片
            for chunk_index in missing_chunks:
                # 分片文件名从1开始
                chunk_filename_index = chunk_index + 1
                chunk_path = f"{file_path}.part{chunk_filename_index}"
                print(f"正在上传分片 {chunk_index} (文件名索引: {chunk_filename_index})...")
                chunk_response = upload_chunk(session_id, chunk_index, chunk_path, jwt_token)
                if chunk_response.status_code != 200:
                    print(f"上传分片 {chunk_index} 失败: {chunk_response.status_code} - {chunk_response.text}")
                    return
                print(f"分片 {chunk_index} 上传结果: {chunk_response.json()}")
            
            # 查询上传进度
            print("查询上传进度...")
            progress_response = get_upload_progress(session_id, jwt_token)
            if progress_response.status_code == 200:
                progress_data = progress_response.json()
                print(f"上传进度: {json.dumps(progress_data, indent=2, ensure_ascii=False)}")
            else:
                print(f"查询进度失败: {progress_response.status_code} - {progress_response.text}")
            
            # 完成上传
            print("正在完成上传...")
            complete_response = complete_upload(session_id, folder_id, jwt_token)
            if complete_response.status_code != 200:
                print(f"完成上传失败: {complete_response.status_code} - {complete_response.text}")
                return
                
            complete_data = complete_response.json()
            print(f"完成上传结果: {json.dumps(complete_data, indent=2, ensure_ascii=False)}")
        
    finally:
        # 清理分片文件
        print("正在清理分片文件...")
        for chunk_path in chunk_paths:
            if os.path.exists(chunk_path):
                os.remove(chunk_path)
    
    print("测试完成!")


if __name__ == "__main__":
    main()
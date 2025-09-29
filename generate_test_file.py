#!/usr/bin/env python3
# -*- coding: utf-8 -*-

import os
import sys
import argparse

def generate_test_file(size_mb, output_path):
    """生成指定大小的测试文件"""
    size_bytes = size_mb * 1024 * 1024
    chunk_size = 1024 * 1024*3  # 3MB
    
    print(f"正在生成 {size_mb}MB 的测试文件: {output_path}")
    
    with open(output_path, "wb") as f:
        written = 0
        while written < size_bytes:
            # 写入一些可预测的数据
            chunk = b"A" * min(chunk_size, size_bytes - written)
            f.write(chunk)
            written += len(chunk)
            
            # 显示进度
            progress = (written / size_bytes) * 100
            print(f"\r进度: {progress:.1f}%", end="", flush=True)
    
    print(f"\n测试文件生成完成: {output_path}")
    print(f"文件大小: {os.path.getsize(output_path)} bytes")

def main():
    parser = argparse.ArgumentParser(description="生成测试文件")
    parser.add_argument("size", type=int, help="文件大小 (MB)")
    parser.add_argument("output", help="输出文件路径")
    
    args = parser.parse_args()
    
    # 检查文件是否已存在
    if os.path.exists(args.output):
        response = input(f"文件 {args.output} 已存在，是否覆盖? (y/N): ")
        if response.lower() != 'y':
            print("操作已取消")
            sys.exit(0)
    
    generate_test_file(args.size, args.output)

if __name__ == "__main__":
    main()
#!/usr/bin/env python3
# -*- coding: utf-8 -*-

import requests
import time
import sys
import threading
import os
from concurrent.futures import ThreadPoolExecutor, as_completed

# 配置
BASE_URL = "http://localhost:8080/api/v1"
FILE_ID = 11  # 使用可以成功下载的文件ID

class DownloadSpeedTest:
    def __init__(self, token, num_connections=4):
        self.token = token
        self.num_connections = num_connections
        self.download_lock = threading.Lock()
        self.total_downloaded = 0
        self.total_length = 0
        self.start_time = None
        self.end_time = None

    def download_single_file(self, thread_id):
        """单连接下载文件，返回下载字节数和耗时"""
        url = f"{BASE_URL}/files/{FILE_ID}/download"
        headers = {
            "Authorization": f"Bearer {self.token}"
        }
        
        try:
            print(f"线程 {thread_id}: 开始下载请求")
            # 记录开始时间
            start_time = time.time()
            
            # 为每个线程创建独立的会话
            session = requests.Session()
            response = session.get(url, headers=headers, stream=True, timeout=30)
            print(f"线程 {thread_id}: 攝到响应，状态码: {response.status_code}")
            
            if response.status_code != 200:
                print(f"线程 {thread_id}: 下载失败，HTTP状态码: {response.status_code}")
                print(f"线程 {thread_id}: 响应内容: {response.text}")
                return 0, 0
                
            # 获取文件大小
            total_length = response.headers.get('content-length')
            total_length = int(total_length) if total_length else 0
            
            print(f"线程 {thread_id}: 开始下载文件，总大小: {total_length} bytes ({total_length / (1024*1024):.2f} MB)")
            
            downloaded = 0
            chunk_size = 8192
            
            # 创建临时文件存储该部分数据
            part_filename = f"temp/downloaded_file_single_{thread_id}"
            print(f"线程 {thread_id}: 开始写入文件 {part_filename}")
            with open(part_filename, "wb") as f:
                for chunk in response.iter_content(chunk_size=chunk_size):
                    if chunk:
                        f.write(chunk)
                        downloaded += len(chunk)
            
            # 计算耗时和速度
            end_time = time.time()
            download_time = end_time - start_time
            speed = downloaded / download_time if download_time > 0 else 0
            speed_mb = speed / (1024 * 1024)
            
            print(f"线程 {thread_id}: 完成下载 {downloaded} 字节，耗时: {download_time:.2f} 秒，速度: {speed_mb:.2f} MB/s")
            return downloaded, download_time
            
        except Exception as e:
            print(f"线程 {thread_id}: 下载过程中出现错误: {str(e)}")
            import traceback
            traceback.print_exc()
            return 0, 0

    def download_file_speed_test_single(self):
        """单连接下载测试（原有功能）"""
        url = f"{BASE_URL}/files/{FILE_ID}/download"
        headers = {
            "Authorization": f"Bearer {self.token}"
        }
        
        print(f"开始测试文件下载速度（单连接）...")
        print(f"下载URL: {url}")
        print(f"请求头: {headers}")
        
        try:
            # 记录开始时间
            start_time = time.time()
            
            # 发起请求
            response = requests.get(url, headers=headers, stream=True, timeout=30)
            print(f"单连接请求状态码: {response.status_code}")
            
            if response.status_code != 200:
                print(f"下载失败，HTTP状态码: {response.status_code}")
                print(f"响应内容: {response.text}")
                print(f"响应头: {response.headers}")
                return
            
            # 获取文件大小
            total_length = response.headers.get('content-length')
            total_length = int(total_length) if total_length else 0
            
            print(f"开始下载文件，总大小: {total_length} bytes ({total_length / (1024*1024):.2f} MB)")
            
            downloaded = 0
            chunk_size = 8192  # 8KB chunks
            last_print_time = start_time
            last_downloaded = 0
            
            # 下载文件内容
            with open(f"temp/downloaded_file_{FILE_ID}_single", "wb") as f:
                for chunk in response.iter_content(chunk_size=chunk_size):
                    if chunk:
                        f.write(chunk)
                        downloaded += len(chunk)
                        
                        # 每隔1秒打印一次速度
                        current_time = time.time()
                        if current_time - last_print_time >= 1.0:
                            speed = (downloaded - last_downloaded) / (current_time - last_print_time)
                            speed_mb = speed / (1024 * 1024)
                            progress = (downloaded / total_length * 100) if total_length > 0 else 0
                            print(f"已下载: {downloaded} bytes ({downloaded / (1024*1024):.2f} MB) "
                                  f"[{progress:.1f}%] - 速度: {speed_mb:.2f} MB/s")
                            
                            last_print_time = current_time
                            last_downloaded = downloaded
            
            # 计算总时间
            end_time = time.time()
            total_time = end_time - start_time
            average_speed = downloaded / total_time if total_time > 0 else 0
            average_speed_mb = average_speed / (1024 * 1024)
            
            print(f"\n单连接下载完成!")
            print(f"总大小: {downloaded} bytes ({downloaded / (1024*1024):.2f} MB)")
            print(f"总耗时: {total_time:.2f} 秒")
            print(f"平均速度: {average_speed_mb:.2f} MB/s")
            
        except Exception as e:
            print(f"下载过程中出现错误: {str(e)}")
            import traceback
            traceback.print_exc()
            return

    def download_file_speed_test_multi(self):
        """多连接下载测试 - 每个线程独立执行单连接下载"""
        print(f"开始测试文件下载速度（{self.num_connections}并发单连接）...")
        
        try:
            self.start_time = time.time()
            self.total_downloaded = 0
            
            # 使用线程池执行多连接下载，每个线程独立完成一次完整下载
            with ThreadPoolExecutor(max_workers=self.num_connections) as executor:
                futures = []
                results = []
                
                for i in range(self.num_connections):
                    # 添加小延迟避免所有线程同时发起请求
                    time.sleep(0.1)
                    future = executor.submit(
                        self.download_single_file, i
                    )
                    futures.append((i, future))
                
                # 等待所有线程完成并收集结果
                total_downloaded = 0
                total_time = 0
                successful_downloads = 0
                
                for thread_id, future in futures:
                    downloaded, download_time = future.result()
                    if downloaded > 0:
                        successful_downloads += 1
                        total_downloaded += downloaded
                        total_time += download_time
                        # 计算该线程的平均速度
                        speed = downloaded / download_time if download_time > 0 else 0
                        speed_mb = speed / (1024 * 1024)
                        print(f"线程 {thread_id} 平均速度: {speed_mb:.2f} MB/s")
                        results.append({
                            'thread_id': thread_id,
                            'downloaded': downloaded,
                            'time': download_time,
                            'speed_mb': speed_mb
                        })
            
            self.end_time = time.time()
            
            # 计算总体统计信息
            overall_time = self.end_time - self.start_time
            overall_speed = total_downloaded / overall_time if overall_time > 0 else 0
            overall_speed_mb = overall_speed / (1024 * 1024)
            
            print(f"\n多连接并发下载完成!")
            print(f"成功下载线程数: {successful_downloads}/{self.num_connections}")
            print(f"总下载数据: {total_downloaded} bytes ({total_downloaded / (1024*1024):.2f} MB)")
            print(f"总耗时: {overall_time:.2f} 秒")
            print(f"总平均速度: {overall_speed_mb:.2f} MB/s")
            print(f"并发连接数: {self.num_connections}")
            
            # 显示每个线程的详细信息
            print("\n各线程详细信息:")
            print("-" * 50)
            for result in results:
                print(f"线程 {result['thread_id']}: "
                      f"下载 {result['downloaded']} 字节, "
                      f"耗时 {result['time']:.2f} 秒, "
                      f"平均速度 {result['speed_mb']:.2f} MB/s")
            
            # 计算平均速度
            if results:
                avg_thread_speed = sum(r['speed_mb'] for r in results) / len(results)
                max_thread_speed = max(r['speed_mb'] for r in results)
                min_thread_speed = min(r['speed_mb'] for r in results)
                print(f"\n线程平均速度统计:")
                print(f"平均速度: {avg_thread_speed:.2f} MB/s")
                print(f"最高速度: {max_thread_speed:.2f} MB/s")
                print(f"最低速度: {min_thread_speed:.2f} MB/s")
            
            # 清理临时文件
            for i in range(self.num_connections):
                part_filename = f"temp/downloaded_file_single_{i}"
                if os.path.exists(part_filename):
                    os.remove(part_filename)
            
        except Exception as e:
            print(f"多连接下载过程中出现错误: {str(e)}")
            import traceback
            traceback.print_exc()
            return

def main():
    token = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoyLCJ1c2VybmFtZSI6Imhhb2JpbiIsImlzcyI6Imdpbi1jbG91ZC1zdG9yYWdlIiwiZXhwIjoxNzU5MTUxMTA4LCJuYmYiOjE3NTg1NDYzMDgsImlhdCI6MTc1ODU0NjMwOH0.zNlGF3HgF2vb8zOZ8Pndbds2wwVTP2-QUvV2N-a5OQw"
    num_connections = 4  # 默认连接数
    
    if len(sys.argv) > 1:
        token = sys.argv[1]
    if len(sys.argv) > 2:
        num_connections = int(sys.argv[2])
    
    tester = DownloadSpeedTest(token, num_connections)
    
    # 运行单连接测试
    tester.download_file_speed_test_single()
    print("\n" + "="*50 + "\n")
    
    # 运行多连接测试
    tester.download_file_speed_test_multi()

if __name__ == "__main__":
    main()
package main

import (
	"fmt"
)

func generate(ch chan int) {
	for i := 2; ; i++ {
		ch <- i		
	}
} // 将生成的数字写入 ch，由于 ch 是无缓冲通道，发送后需要等待接收方读取才会继续生成下一个数

func filter(in chan int, out chan int, prime int) {
	for {
		num := <-in
		if num%prime != 0 {
			out <- num		//检测质数写入out
		}
	}
}

func main() {
	ch := make(chan int)    //创建通道ch
	go generate(ch)			//go并发生成数字
	for i := 0; i < 6; i++ {
		prime := <-ch       //第一次循环将2传给prime,ch继续生成变为3
		fmt.Printf("prime:%d\n", prime)
		out := make(chan int)
		go filter(ch, out, prime)
		ch = out            //out中的数写入ch,衔接下一轮循环中的prime
	}
}

/*
问题回答：
1. 功能：实现了一个基于并发管道（Daisy-chain）的埃拉托斯特尼素数筛，依次输出前 6 个质数（2, 3, 5, 7, 11, 13）。
2. 利用的 Go 特性：Goroutine（轻量级协程）与无缓冲 Channel（通道通信与同步），通过“以通信来共享内存”串联起多级过滤器。
3. 是否有性能提升：没有，反而比普通单线程素数筛更慢。因为每找到一个质数都会新建一个 goroutine 和无缓冲 channel，大量协程调度与 channel 阻塞同步的开销远大于简单的整数取模运算。
*/
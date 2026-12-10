package api

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/koliader/booking-api/internal/transport/api/apierror"
)

// idleTTL is how long a client's bucket is kept after its last request.
const idleTTL = 10 * time.Minute

// ipLimiter is a token bucket per client IP, kept in memory. That fits one
// instance; several would need a shared store.
type ipLimiter struct {
	every time.Duration
	burst int

	mu        sync.Mutex
	clients   map[string]*client
	lastSweep time.Time
	now       func() time.Time
}

type client struct {
	limiter *rate.Limiter
	seen    time.Time
}

// newIPLimiter allows burst requests at once, then one every `every`.
func newIPLimiter(every time.Duration, burst int) *ipLimiter {
	return &ipLimiter{every: every, burst: burst, clients: map[string]*client{}, now: time.Now}
}

// reserve takes a token for ip, or says how long until one is free.
func (l *ipLimiter) reserve(ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if now.Sub(l.lastSweep) > idleTTL {
		for k, c := range l.clients {
			if now.Sub(c.seen) > idleTTL {
				delete(l.clients, k)
			}
		}
		l.lastSweep = now
	}

	c, ok := l.clients[ip]
	if !ok {
		c = &client{limiter: rate.NewLimiter(rate.Every(l.every), l.burst)}
		l.clients[ip] = c
	}
	c.seen = now
	r := c.limiter.ReserveN(now, 1)
	if delay := r.DelayFrom(now); delay > 0 {
		r.CancelAt(now)
		return false, delay
	}
	return true, 0
}

// middleware answers 429 with Retry-After once a client is over the limit.
func (l *ipLimiter) middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ok, wait := l.reserve(ctx.ClientIP())
		if !ok {
			ctx.Header("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
			ctx.AbortWithStatusJSON(http.StatusTooManyRequests,
				apierror.ErrorResponse("too many requests, try again later"))
			return
		}
		ctx.Next()
	}
}

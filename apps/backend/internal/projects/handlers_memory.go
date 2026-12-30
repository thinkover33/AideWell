package projects

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (h *Handler) searchMemory(c *gin.Context) {
	req := MemoryQuery{Query: c.Query("q"), Key: c.Query("key")}
	if raw := c.Query("before_revision"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			h.writeError(c, invalidInputError(err))
			return
		}
		req.BeforeRevision = n
	}
	result, err := h.service.SearchMemory(c.Request.Context(), c.Param("id"), c.Param("projectID"), req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) writeMemory(c *gin.Context) {
	var req MemoryWrite
	if err := decodeStrictJSON(c, &req); err != nil {
		h.writeError(c, invalidInputError(err))
		return
	}
	result, err := h.service.WriteMemory(c.Request.Context(), c.Param("id"), c.Param("projectID"), req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

package devapi

import (
	goerrors "errors"
	"log/slog"

	siteModel "api/internal/platform/site/model"
	apperr "api/pkg/errors"
	"api/pkg/response"
	"api/pkg/secretbox"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

type OGKeyHandler struct {
	svc *OGKeyService
}

func NewOGKeyHandler(svc *OGKeyService) *OGKeyHandler {
	return &OGKeyHandler{svc: svc}
}

func (h *OGKeyHandler) RegisterSelfService(r fiber.Router) {
	r.Get("/apps/:client_id/og-keys", h.listOwned)
	r.Post("/apps/:client_id/og-keys", h.mintOwned)
	r.Delete("/apps/:client_id/og-keys/:key_id", h.deleteOwned)
}

func (h *OGKeyHandler) RegisterAdmin(r fiber.Router) {
	r.Get("/apps/:client_id/og-keys", h.list)
	r.Post("/apps/:client_id/og-keys", h.mint)
	r.Delete("/apps/:client_id/og-keys/:key_id", h.delete)
}

// RegisterS2S mounts the list nextmoe-og polls. It carries every signing
// secret, so a valid client is not enough: the client must hold og:registry,
// which only ren can grant.
func (h *OGKeyHandler) RegisterS2S(v1 fiber.Router, clientAuth fiber.Handler, clientOf func(fiber.Ctx) *siteModel.OAuthClient) {
	v1.Get("/og/registry", clientAuth, func(c fiber.Ctx) error {
		client := clientOf(c)
		if client == nil {
			return response.Unauthorized(c, apperr.ErrAuthUnauthorized)
		}
		if _, ok := client.CheckScope(ScopeOGRegistry); !ok {
			return response.ForbiddenMsg(c, apperr.ErrForbidden, "this client needs the og:registry scope")
		}
		return h.registry(c)
	})
}

type mintOGKeyRequest struct {
	Brand string `json:"brand"`
}

type ogKeyView struct {
	ID        string `json:"id"`
	Brand     string `json:"brand"`
	CreatedAt string `json:"created_at"`
}

type mintedOGKeyView struct {
	ogKeyView
	Key string `json:"key"`
}

func toOGKeyView(k *OGKey) ogKeyView {
	return ogKeyView{
		ID:        k.KeyID,
		Brand:     k.Brand,
		CreatedAt: k.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

func (h *OGKeyHandler) listOwned(c fiber.Ctx) error {
	ownerID, ok := ownerFromCtx(c)
	if !ok {
		return response.Unauthorized(c, apperr.ErrAuthUnauthorized)
	}
	keys, err := h.svc.ListOwned(c.Context(), ownerID, c.Params("client_id"))
	return respondOGKeys(c, keys, err)
}

func (h *OGKeyHandler) list(c fiber.Ctx) error {
	keys, err := h.svc.List(c.Context(), c.Params("client_id"))
	return respondOGKeys(c, keys, err)
}

func respondOGKeys(c fiber.Ctx, keys []OGKey, err error) error {
	if err != nil {
		return ogKeyError(c, err)
	}
	out := make([]ogKeyView, len(keys))
	for i := range keys {
		out[i] = toOGKeyView(&keys[i])
	}
	return response.Success(c, out)
}

func (h *OGKeyHandler) mintOwned(c fiber.Ctx) error {
	ownerID, ok := ownerFromCtx(c)
	if !ok {
		return response.Unauthorized(c, apperr.ErrAuthUnauthorized)
	}
	var req mintOGKeyRequest
	if err := c.Bind().JSON(&req); err != nil {
		return response.BadRequest(c, apperr.ErrBadRequest)
	}
	key, plaintext, err := h.svc.MintOwned(c.Context(), ownerID, c.Params("client_id"), req.Brand)
	return respondMintedOGKey(c, key, plaintext, err)
}

func (h *OGKeyHandler) mint(c fiber.Ctx) error {
	var req mintOGKeyRequest
	if err := c.Bind().JSON(&req); err != nil {
		return response.BadRequest(c, apperr.ErrBadRequest)
	}
	byUserID, _ := c.Locals("user_id").(uint)
	key, plaintext, err := h.svc.Mint(c.Context(), c.Params("client_id"), req.Brand, byUserID)
	return respondMintedOGKey(c, key, plaintext, err)
}

func respondMintedOGKey(c fiber.Ctx, key *OGKey, plaintext string, err error) error {
	if err != nil {
		return ogKeyError(c, err)
	}
	return response.Success(c, mintedOGKeyView{ogKeyView: toOGKeyView(key), Key: plaintext})
}

func (h *OGKeyHandler) deleteOwned(c fiber.Ctx) error {
	ownerID, ok := ownerFromCtx(c)
	if !ok {
		return response.Unauthorized(c, apperr.ErrAuthUnauthorized)
	}
	if err := h.svc.DeleteOwned(c.Context(), ownerID, c.Params("client_id"), c.Params("key_id")); err != nil {
		return ogKeyError(c, err)
	}
	return response.Success(c, nil)
}

func (h *OGKeyHandler) delete(c fiber.Ctx) error {
	byUserID, _ := c.Locals("user_id").(uint)
	if err := h.svc.Delete(c.Context(), c.Params("client_id"), c.Params("key_id"), byUserID); err != nil {
		return ogKeyError(c, err)
	}
	return response.Success(c, nil)
}

func (h *OGKeyHandler) registry(c fiber.Ctx) error {
	reg, etag, err := h.svc.Registry(c.Context(), c.Get("If-None-Match"))
	if err != nil {
		return ogKeyError(c, err)
	}
	c.Set("ETag", etag)
	c.Set("Cache-Control", "no-store")
	if reg == nil {
		return c.SendStatus(fiber.StatusNotModified)
	}
	return response.Success(c, reg)
}

func ogKeyError(c fiber.Ctx, err error) error {
	if resp, handled := selfServicePolicyError(c, err); handled {
		return resp
	}
	switch {
	case goerrors.Is(err, gorm.ErrRecordNotFound):
		return response.NotFound(c, apperr.ErrNotFound)
	case goerrors.Is(err, ErrOGBrandInvalid):
		return response.BadRequestMsg(c, apperr.ErrValidationFailed, "站名需要 1–24 个可见字符")
	case goerrors.Is(err, ErrOGBrandReserved):
		return response.BadRequestMsg(c, apperr.ErrValidationFailed, "站名不能使用 NextMoe 或旗下站点的名字，也不能自称官方")
	case goerrors.Is(err, ErrOGKeyLimitReached):
		return response.BadRequestMsg(c, apperr.ErrValidationFailed, "每个应用最多 5 枚分享图密钥，请先删除不用的")
	case goerrors.Is(err, ErrAppNotEnabled):
		return response.Error(c, fiber.StatusConflict, apperr.ErrValidationFailed, "应用未启用，启用后才能生成分享图密钥")
	case goerrors.Is(err, secretbox.ErrNoKey):
		slog.Error("devapi share-card keys need KUN_CONFIG_KEK")
		return response.Error(c, fiber.StatusServiceUnavailable, apperr.ErrOperationFailed, "oauth 未配置 KUN_CONFIG_KEK，分享图密钥不可用")
	default:
		slog.Error("devapi share-card key operation failed", "err", err)
		return response.InternalError(c, apperr.ErrOperationFailed)
	}
}

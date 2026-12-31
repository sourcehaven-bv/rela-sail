"""Use the fused inference kernel in Qwen's frozen recurrent prefix."""

import mlx.core as mx
from mlx_lm import lora
from mlx_lm.models.qwen3_5 import Model


class LastLayer(Model):
    def train(self, mode=True):
        super().train(mode)
        for layer in self.layers[:-1]:
            layer.eval()
        return self


def load(*args, **kwargs):
    model, tokenizer = original_load(*args, **kwargs)
    assert type(model) is Model and not model.layers[-1].is_linear
    model.__class__ = LastLayer
    return model, tokenizer


if __name__ == "__main__":
    mx.set_cache_limit(256 * 1024**2)
    original_load = lora.load
    lora.load = load
    lora.main()

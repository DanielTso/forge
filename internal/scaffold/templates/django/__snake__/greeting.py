"""Business logic, kept free of HTTP so it is easy to test and reuse."""

MAX_NAME_LENGTH = 100


def greet(name: str = "") -> str:
    """Return a greeting for ``name``, or for the world if it is empty."""
    clean = name.strip()[:MAX_NAME_LENGTH]
    return f"Hello, {clean or 'world'}!"

import pytest
from pytest_django import Settings


@pytest.fixture(autouse=True)
def _static_files_without_collectstatic(settings: Settings) -> None:
    """Tests run without collectstatic: no hashed-name manifest, no STATIC_ROOT for WhiteNoise."""
    settings.STATIC_ROOT = None
    settings.STORAGES = {
        **settings.STORAGES,
        "staticfiles": {"BACKEND": "django.contrib.staticfiles.storage.StaticFilesStorage"},
    }

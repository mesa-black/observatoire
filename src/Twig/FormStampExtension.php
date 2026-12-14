<?php

namespace App\Twig;

use App\Newsletter\FormStamp;
use Twig\Attribute\AsTwigFunction;

/** {{ lettre_cachet() }}: the sign-up form's signed time (App\Newsletter\FormStamp). */
final readonly class FormStampExtension
{
    public function __construct(private FormStamp $stamp)
    {
    }

    #[AsTwigFunction('lettre_cachet')]
    public function stamp(): string
    {
        return $this->stamp->issue();
    }
}

<?php

namespace App\Controller\Admin;

use App\Repository\PasskeyRepository;
use Symfony\Bundle\FrameworkBundle\Controller\AbstractController;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\Routing\Attribute\Route;
use Symfony\Component\Security\Http\Authentication\AuthenticationUtils;

final class SecurityController extends AbstractController
{
    #[Route('/admin/connexion', name: 'admin_login', methods: ['GET', 'POST'])]
    public function login(AuthenticationUtils $auth, PasskeyRepository $passkeys): Response
    {
        return $this->render('admin/login.html.twig', [
            'error' => $auth->getLastAuthenticationError(),
            // No passkey registered, no passkey button: the browser would offer
            // a security key or a phone's QR code, and the server would refuse
            // whatever came back (2026-12-13). The first one is added from
            // Sécurité, once in with the password and the code.
            'passkeys' => [] !== $passkeys->all(),
        ]);
    }

    #[Route('/admin/deconnexion', name: 'admin_logout', methods: ['GET'])]
    public function logout(): never
    {
        throw new \LogicException('Intercepted by the firewall.');
    }
}
